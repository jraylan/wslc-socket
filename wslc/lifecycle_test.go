package wslc

import (
	"strings"
	"testing"

	"github.com/jraylan/wslc-socket/internal/fakewslc"
)

// A caller that cleans up after a failed start must not be told that a
// container which is up and running failed to start.
func TestContainerStartOnRunningContainerSucceeds(t *testing.T) {
	for name, tc := range map[string]struct {
		inspect string
		wantErr bool
	}{
		"running":      {`[{"State":{"Running":true,"Status":"running"}}]`, false},
		"created":      {`[{"State":{"Running":false,"Status":"created"}}]`, true},
		"unreadable":   {`not json`, true},
		"no rows":      {`[]`, true},
		"empty stdout": {``, true},
	} {
		t.Run(name, func(t *testing.T) {
			bin, _ := fakewslc.Install(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{
				"container start":   {Stderr: "boom", ExitCode: 1},
				"container inspect": {Stdout: tc.inspect},
			}})
			_, err := NewWSLContainer(bin).ContainerStart("web")
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), "boom") {
				t.Errorf("err = %v, want the original start failure", err)
			}
		})
	}
}

func TestContainerRemoveRefusedDuringRestart(t *testing.T) {
	bin, rec := fakewslc.Install(t, fakewslc.Fake{})
	w := NewWSLContainer(bin)

	endFirst, endSecond := w.beginRestart("web"), w.beginRestart("web")
	endFirst()
	if _, err := w.ContainerRemove("web", true, "--volumes"); err == nil || !strings.Contains(err.Error(), "ERROR_SHARING_VIOLATION") {
		t.Fatalf("remove during restart: err = %v, want ERROR_SHARING_VIOLATION", err)
	}
	if calls := rec.Calls(); len(calls) != 0 {
		t.Fatalf("wslc was called during the restart: %q", calls)
	}
	if _, err := w.ContainerRemove("other", true); err != nil {
		t.Errorf("removing another container: %v", err)
	}

	endSecond()
	if _, err := w.ContainerRemove("web", true); err != nil {
		t.Errorf("remove after restart: %v", err)
	}
	if _, err := w.ContainerRestart("web"); err != nil {
		t.Fatal(err)
	}
	if len(w.restarting) != 0 {
		t.Errorf("restarting = %v after ContainerRestart returned", w.restarting)
	}
}
