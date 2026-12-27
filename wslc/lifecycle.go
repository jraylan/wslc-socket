package wslc

import (
	"encoding/json"
	"fmt"
)

// containerRunning reports whether wslc says the container is running. Any
// doubt (inspect failed, unexpected output) counts as not running.
func (w *WSLContainer) containerRunning(name string) bool {
	out, err := w.ContainerInspect(name)
	if err != nil {
		return false
	}
	var rows []struct {
		State struct{ Running bool }
	}
	return json.Unmarshal([]byte(out), &rows) == nil && len(rows) == 1 && rows[0].State.Running
}

// beginRestart marks a container as restarting until the returned func runs.
// Restarts of the same container may overlap, so they are counted.
func (w *WSLContainer) beginRestart(name string) (end func()) {
	w.restartMu.Lock()
	defer w.restartMu.Unlock()
	if w.restarting == nil {
		w.restarting = map[string]int{}
	}
	w.restarting[name]++
	return func() {
		w.restartMu.Lock()
		defer w.restartMu.Unlock()
		if w.restarting[name]--; w.restarting[name] == 0 {
			delete(w.restarting, name)
		}
	}
}

// checkNotRestarting fails while a restart of the container is in progress.
// The error carries wslc's own "in use" code, which the API turns into a 409.
func (w *WSLContainer) checkNotRestarting(name string) error {
	w.restartMu.Lock()
	defer w.restartMu.Unlock()
	if w.restarting[name] > 0 {
		return fmt.Errorf("container %s is restarting and can't be removed: ERROR_SHARING_VIOLATION", name)
	}
	return nil
}
