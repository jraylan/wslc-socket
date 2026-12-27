package api

import (
	"net/http"
	"slices"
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
