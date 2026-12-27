package api

import (
	"log/slog"
	"strings"
	"time"

	"github.com/jraylan/wslc-socket/common"
)

// autoRemoveLabel marks containers created with --rm. The server removes those
// itself, and the label is how it finds them again after being restarted.
const autoRemoveLabel = "io.github.jraylan.wslc-socket.auto-remove"

const (
	autoRemoveRetryMin = time.Second
	autoRemoveRetryMax = 30 * time.Second
	// resumeRetryAfter spaces out attempts to list leftovers when wslc fails.
	resumeRetryAfter = 5 * time.Second
)

// EnableAutoRemoveResume makes the server pick up --rm containers left by an
// earlier run. It happens on the first request that needs containers, not at
// startup, so an idle server doesn't boot the wslc session. Call before Listen.
func (s *Server) EnableAutoRemoveResume() {
	s.resumePending = true
}

// resumeAutoRemove looks for --rm containers this process doesn't know about.
func (s *Server) resumeAutoRemove(path string) {
	if strings.HasSuffix(path, "/_ping") || strings.HasSuffix(path, "/version") {
		return
	}
	s.resumeMu.Lock()
	defer s.resumeMu.Unlock()
	if !s.resumePending || time.Now().Before(s.resumeNext) {
		return
	}
	out, err := s.WSL.ContainerList("--all", "--format", "json", "--filter", "label="+autoRemoveLabel+"=true")
	if err != nil {
		slog.Debug("could not look for leftover --rm containers", "err", err)
		s.resumeNext = time.Now().Add(resumeRetryAfter)
		return
	}
	s.resumePending = false
	rows, _ := parseJSONLines(out)
	for _, row := range rows {
		name := containerRowName(row)
		if name == "" || normalizeStringMap(row["Labels"])[autoRemoveLabel] != "true" {
			continue
		}
		s.startMu.Lock()
		m := s.meta[name]
		if m == nil {
			m = &containerMeta{autoRemove: true}
			if s.meta == nil {
				s.meta = map[string]*containerMeta{}
			}
			s.meta[name] = m
		}
		s.startMu.Unlock()
		s.Store.Register(name)
		// Like Docker, a container that was never started is kept until it is.
		if strings.ToLower(str(row["State"])) != "created" {
			s.watchAutoRemove(name, m)
		}
	}
}

// watchAutoRemove removes a --rm container once it has exited. One watcher per
// container is enough, however often it is started.
func (s *Server) watchAutoRemove(name string, m *containerMeta) {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if s.closed || m.watching {
		return
	}
	m.watching = true
	s.bgWG.Add(1)
	go s.removeOnExit(name, m)
}

// removeOnExit follows the container until it is gone. A lost event stream, a
// restart or a failed removal only means looking again a little later.
func (s *Server) removeOnExit(name string, m *containerMeta) {
	defer s.bgWG.Done()
	for wait := s.autoRemoveRetry; ; wait = min(wait*2, autoRemoveRetryMax) {
		began := time.Now()
		if s.tryAutoRemove(name, m) {
			return
		}
		if time.Since(began) > autoRemoveRetryMax {
			wait = s.autoRemoveRetry // it had been running fine for a while
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// tryAutoRemove waits for the container to exit and removes it. It reports
// whether there is nothing left to do.
func (s *Server) tryAutoRemove(name string, m *containerMeta) (done bool) {
	if !s.isCurrentMeta(name, m) {
		return true
	}
	status, id, since, err := s.autoRemoveState(name)
	if err != nil {
		return s.autoRemoveGone(name, m, err)
	}
	if status != "exited" && status != "dead" {
		_, _, destroyed, _, errMsg := s.waitContainerEvents(s.ctx, id, name, since, false, nil)
		if s.ctx.Err() != nil {
			return true
		}
		if destroyed {
			s.forgetContainerMeta(name, m)
			return true
		}
		if errMsg != "" {
			slog.Debug("lost the events of a --rm container; retrying", "container", name, "err", errMsg)
			return false
		}
	}
	if !s.waitAttachDone(s.ctx, m) {
		return true
	}
	if !s.isCurrentMeta(name, m) {
		return true
	}
	// The exit may have been one half of a restart.
	if status, _, _, err = s.autoRemoveState(name); err != nil {
		return s.autoRemoveGone(name, m, err)
	}
	if status == "running" || status == "restarting" || status == "paused" {
		return false
	}
	// Without --force: should it be running again by now, wslc refuses.
	if _, err := s.WSL.ContainerRemove(name, false, "--volumes"); err != nil {
		slog.Debug("could not remove an exited --rm container; retrying", "container", name, "err", err)
		return s.autoRemoveGone(name, m, err)
	}
	s.forgetContainerMeta(name, m)
	return true
}

func (s *Server) autoRemoveState(name string) (status, id string, since time.Time, err error) {
	out, err := s.WSL.ContainerInspect(name)
	if err != nil {
		return "", "", time.Time{}, err
	}
	obj, err := parseJSON(out)
	if err != nil {
		return "", "", time.Time{}, err
	}
	state, _ := obj["State"].(map[string]any)
	return strings.ToLower(str(state["Status"])), str(obj["Id"]), eventSince(state, obj), nil
}

// autoRemoveGone reports whether err means that the container no longer exists.
func (s *Server) autoRemoveGone(name string, m *containerMeta, err error) bool {
	if !strings.Contains(err.Error(), "WSLC_E_CONTAINER_NOT_FOUND") {
		return false
	}
	s.forgetContainerMeta(name, m)
	return true
}

// isCurrentMeta is false once the container was deleted or its name reused.
func (s *Server) isCurrentMeta(name string, m *containerMeta) bool {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	return s.meta[name] == m
}

// forgetContainerMeta drops what is known about a container, unless its name
// already belongs to a newer one.
func (s *Server) forgetContainerMeta(name string, m *containerMeta) {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if s.meta[name] == m {
		delete(s.meta, name)
		s.Store.Forget(common.Sha256Hex(name))
	}
}
