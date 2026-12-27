package api

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jraylan/wslc-socket/internal/fakewslc"
)

const autoRemoveBody = `{"Image":"alpine","HostConfig":{"AutoRemove":true}}`

func countRemovals(rec *fakewslc.Recorder) (n int) {
	for _, call := range rec.Calls() {
		if len(call) > 1 && call[0] == "container" && call[1] == "rm" {
			n++
		}
	}
	return n
}

// Starting a --rm container that is already running must leave it alone, even
// if wslc reports the second start as a failure.
func TestStartOfRunningAutoRemoveContainerKeepsIt(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{
		"container start":   {Stderr: "already running", ExitCode: 1},
		"container inspect": {Stdout: `[{"Id":"cid","Name":"/job","State":{"Status":"running","Running":true}}]`},
		"events":            {Delay: 5 * time.Second},
	}})
	if w := do(s, http.MethodPost, "/v1.57/containers/create?name=job", autoRemoveBody); w.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", w.Code, w.Body)
	}
	if w := do(s, http.MethodPost, "/v1.57/containers/job/start", ""); w.Code != http.StatusNoContent {
		t.Errorf("start = %d, want 204: %s", w.Code, w.Body)
	}
	if n := countRemovals(rec); n != 0 {
		t.Errorf("a running container was removed: %q", rec.Calls())
	}
}

// A restart emits the same die event as an exit. A --rm container must not be
// removed because of it.
func TestRestartOfAutoRemoveContainerKeepsIt(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{
		"container restart": {Delay: 1500 * time.Millisecond},
		"container inspect": {Stdout: `[{"Id":"cid","Name":"/job","State":{"Status":"running","Running":true,"StartedAt":"1970-01-01T00:00:01Z"}}]`},
		"events":            {Stdout: `{"Action":"die","timeNano":2000000000,"Actor":{"ID":"cid","Attributes":{"name":"job","exitCode":"0"}}}` + "\n"},
	}})
	if w := do(s, http.MethodPost, "/v1.57/containers/create?name=job", autoRemoveBody); w.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", w.Code, w.Body)
	}

	restarted := make(chan int, 1)
	go func() { restarted <- do(s, http.MethodPost, "/v1.57/containers/job/restart", "").Code }()
	isRestart := func(call []string) bool { return len(call) > 1 && call[1] == "restart" }
	for deadline := time.Now().Add(5 * time.Second); !slices.ContainsFunc(rec.Calls(), isRestart); {
		if time.Now().After(deadline) {
			t.Fatal("restart never reached wslc")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Whoever watches for the exit sees the die event while the restart runs.
	if w := do(s, http.MethodPost, "/v1.57/containers/job/start", ""); w.Code != http.StatusNoContent {
		t.Fatalf("start = %d: %s", w.Code, w.Body)
	}
	if code := <-restarted; code != http.StatusNoContent {
		t.Errorf("restart = %d, want 204", code)
	}
	if n := countRemovals(rec); n != 0 {
		t.Errorf("the restarting container was removed: %q", rec.Calls())
	}
}

// Losing the event stream, or an exit that turns out to be a restart, must not
// make the server forget that the container has to go.
func TestAutoRemoveIsRetried(t *testing.T) {
	const running = `[{"Id":"cid","Name":"/job","State":{"Status":"running","Running":true,"StartedAt":"1970-01-01T00:00:01Z"}}]`
	die := `{"Action":"die","timeNano":2000000000,"Actor":{"ID":"cid","Attributes":{"name":"job","exitCode":"0"}}}` + "\n"
	for name, first := range map[string]map[string]fakewslc.Fake{
		"event stream lost":  {"container inspect": {Stdout: running}, "events": {Stderr: "WSLC_E_EVENTS_LOST", ExitCode: 1}},
		"running again":      {"container inspect": {Stdout: running}, "events": {Stdout: die}},
		"inspect fails":      {"container inspect": {Stderr: "E_FAIL", ExitCode: 1}},
		"removal is refused": {"container inspect": {Stdout: `[{"State":{"Status":"exited"}}]`}, "container rm": {Stderr: "E_FAIL", ExitCode: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			s, rec := newTestServer(t, fakewslc.Fake{Routes: first})
			s.setContainerMeta("job", &hostConfig{AutoRemove: true})
			m := s.meta["job"]
			if s.tryAutoRemove("job", m) {
				t.Fatal("gave up on the container")
			}
			if n := countRemovals(rec); n != 0 && name != "removal is refused" {
				t.Fatalf("container removed too early: %q", rec.Calls())
			}

			exited, rec2 := newTestServer(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{
				"container inspect": {Stdout: `[{"State":{"Status":"exited"}}]`},
			}})
			s.WSL = exited.WSL
			if !s.tryAutoRemove("job", m) {
				t.Fatal("exited container was not removed")
			}
			if got := rec2.Last(); !slices.Equal(got, []string{"container", "rm", "--volumes", "job"}) {
				t.Errorf("last call = %q, want an unforced rm", got)
			}
			if len(s.meta) != 0 {
				t.Errorf("meta = %v, want empty", s.meta)
			}
		})
	}
}

func TestAutoRemoveStopsWhenContainerIsGone(t *testing.T) {
	s, _ := newTestServer(t, fakewslc.Fake{Stderr: "WSLC_E_CONTAINER_NOT_FOUND", ExitCode: 1})
	s.setContainerMeta("job", &hostConfig{AutoRemove: true})
	if !s.tryAutoRemove("job", s.meta["job"]) || len(s.meta) != 0 {
		t.Errorf("still following a container that no longer exists: %v", s.meta)
	}
	if !s.tryAutoRemove("job", &containerMeta{}) {
		t.Error("still following a container whose name was reused")
	}
}

func TestResumeAutoRemoveAfterRestart(t *testing.T) {
	label := autoRemoveLabel + "=true"
	s, rec := newTestServer(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{
		"container ls --all --format json --filter": {Stdout: `{"Names":"left","State":"exited","Labels":"` + label + `"}` + "\n" +
			`{"Names":"fresh","State":"created","Labels":"` + label + `"}` + "\n" +
			`{"Names":"other","State":"exited","Labels":"a=b"}` + "\n"},
		"container inspect": {Stdout: `[{"State":{"Status":"exited"}}]`},
	}})
	do(s, http.MethodGet, "/v1.57/volumes", "")
	if n := len(rec.Calls()); n != 1 {
		t.Fatalf("resume ran without being enabled: %q", rec.Calls())
	}

	s.EnableAutoRemoveResume()
	do(s, http.MethodGet, "/v1.57/_ping", "")
	if n := len(rec.Calls()); n != 1 {
		t.Fatalf("a ping reached wslc: %q", rec.Calls())
	}
	do(s, http.MethodGet, "/v1.57/volumes", "")
	do(s, http.MethodGet, "/v1.57/volumes", "")
	for deadline := time.Now().Add(5 * time.Second); countRemovals(rec) == 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	s.Close()

	var lists int
	var removed []string
	for _, call := range rec.Calls() {
		switch line := strings.Join(call, " "); {
		case strings.HasPrefix(line, "container ls"):
			lists++
		case strings.HasPrefix(line, "container rm"):
			removed = append(removed, line)
		}
	}
	if lists != 1 || !slices.Equal(removed, []string{"container rm --volumes left"}) {
		t.Errorf("lists = %d, removed = %q; want one list and only \"left\" removed", lists, removed)
	}
	if m := s.getContainerMeta("fresh"); !m.autoRemove {
		t.Error("a created --rm container lost its flag")
	}
}

func TestLogsReportFailureWithoutStderr(t *testing.T) {
	path := "/v1.57/containers/web/logs?stdout=1&details=1"
	s, rec := newTestServer(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{
		"container inspect": {Stdout: `[{}]`},
		"container logs":    {Stdout: "out\n", Stderr: strings.Repeat("x", 5000) + " E_FAIL", ExitCode: 1},
	}})
	o, e := readFrames(t, do(s, http.MethodGet, path, "").Body.Bytes())
	if o != "out\n" || !strings.Contains(e, "Error grabbing logs") || !strings.Contains(e, "E_FAIL") || len(e) > 2*tailBufferSize {
		t.Errorf("stdout = %q, stderr = %q; want the output and a short error", o, e)
	}
	if !slices.Contains(rec.Last(), "--details") {
		t.Errorf("wslc args = %q, want --details", rec.Last())
	}

	s, _ = newTestServer(t, fakewslc.Fake{Stdout: "out\n", Stderr: "container's own stderr"})
	if o, e := readFrames(t, do(s, http.MethodGet, path, "").Body.Bytes()); o != "out\n" || e != "" {
		t.Errorf("success: stdout = %q, stderr = %q; want no stderr", o, e)
	}
}
