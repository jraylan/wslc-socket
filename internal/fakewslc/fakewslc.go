// Package fakewslc lets tests stand in for wslc.exe without installing it.
//
// Install hands out a small helper binary (cmd/fakewslc) as the "wslc" binary.
// When that process is started by Install, Main records the arguments, prints
// the canned output and exits.
package fakewslc

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	envActive = "FAKE_WSLC_ACTIVE"
	envLog    = "FAKE_WSLC_LOG"
	envConfig = "FAKE_WSLC_CONFIG"
)

// Main must be the first thing TestMain calls. It returns normally when the
// process is a regular test run.
func Main() {
	if os.Getenv(envActive) != "1" {
		return
	}
	var cfg Fake
	if b, err := os.ReadFile(os.Getenv(envConfig)); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	cmdLine := strings.Join(os.Args[1:], " ")
	bestLen := -1
	for prefix, route := range cfg.Routes {
		if strings.HasPrefix(cmdLine, prefix) && len(prefix) > bestLen {
			bestLen = len(prefix)
			cfg = route
		}
	}
	if path := os.Getenv(envLog); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			_ = json.NewEncoder(f).Encode(os.Args[1:])
			_ = f.Close()
		}
		// Callers that don't set Stdin give us the null device, so this
		// returns at once with nothing.
		if !cfg.SkipStdin {
			if in, err := io.ReadAll(os.Stdin); err == nil {
				_ = os.WriteFile(path+".stdin", in, 0o600)
			}
		}
	}
	if cfg.WriteOutput != "" {
		for i := 1; i+1 < len(os.Args); i++ {
			if os.Args[i] == "--output" {
				_ = os.WriteFile(os.Args[i+1], []byte(cfg.WriteOutput), 0o600)
				break
			}
		}
	}
	if cfg.Stdout != "" {
		_, _ = os.Stdout.WriteString(cfg.Stdout)
	}
	if cfg.Stderr != "" {
		fmt.Fprint(os.Stderr, cfg.Stderr)
	}
	if cfg.Delay > 0 {
		time.Sleep(cfg.Delay)
	}
	os.Exit(cfg.ExitCode)
}

// Fake describes what the fake binary answers on every call.
type Fake struct {
	Stdout   string
	Stderr   string
	ExitCode int
	// SkipStdin makes the fake exit without reading stdin, like `true`.
	SkipStdin bool
	// Delay sleeps before exiting (after writing output).
	Delay time.Duration
	// WriteOutput writes its content to the path following --output, if any.
	WriteOutput string
	// Routes overrides Fake when strings.Join(args, " ") matches a key prefix.
	Routes map[string]Fake
}

// Recorder reads back the argument lists the fake received.
type Recorder struct {
	t    *testing.T
	path string
}

// Install configures the environment so that running the returned binary path
// behaves as the fake. It uses t.Setenv, so the calling test can't be parallel.
// helperBinary builds the fake wslc executable once per test run.
//
// The fake used to be the test binary itself. Under -race every spawn of it
// paid for the race runtime's startup, about a second on Windows, so packages
// that call wslc dozens of times took a minute in CI. The helper is built
// without -race: it only replays canned output, so it has no races to find.
var helperBinary = sync.OnceValues(func() (string, error) {
	_, file, _, _ := runtime.Caller(0)
	cmdDir := filepath.Join(filepath.Dir(file), "cmd", "fakewslc")
	dir, err := os.MkdirTemp("", "fakewslc-")
	if err != nil {
		return "", err
	}
	exe := filepath.Join(dir, "fakewslc.exe")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = cmdDir
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%v: %s", err, out)
	}
	return exe, nil
})

func Install(t *testing.T, f Fake) (bin string, rec *Recorder) {
	t.Helper()
	exe, err := helperBinary()
	if err != nil {
		// Without a Go toolchain at test time, fall back to the test binary.
		t.Logf("building the fake wslc helper, falling back to the test binary: %v", err)
		exe, err = os.Executable()
		if err != nil {
			t.Fatalf("os.Executable: %v", err)
		}
	}
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.jsonl")
	cfgPath := filepath.Join(dir, "config.json")
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("marshal fake config: %v", err)
	}
	if err := os.WriteFile(cfgPath, b, 0o600); err != nil {
		t.Fatalf("write fake config: %v", err)
	}
	t.Setenv(envActive, "1")
	t.Setenv(envLog, logPath)
	t.Setenv(envConfig, cfgPath)
	return exe, &Recorder{t: t, path: logPath}
}

// Calls returns every argument list in call order.
func (r *Recorder) Calls() [][]string {
	r.t.Helper()
	f, err := os.Open(r.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		r.t.Fatalf("open call log: %v", err)
	}
	defer f.Close()
	var calls [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var args []string
		if err := json.Unmarshal(sc.Bytes(), &args); err != nil {
			r.t.Fatalf("decode call log: %v", err)
		}
		calls = append(calls, args)
	}
	return calls
}

// LastStdin returns what the most recent call read from stdin.
func (r *Recorder) LastStdin() []byte {
	r.t.Helper()
	b, err := os.ReadFile(r.path + ".stdin")
	if err != nil {
		r.t.Fatalf("read stdin log: %v", err)
	}
	return b
}

// Last returns the most recent argument list, failing the test if there is none.
func (r *Recorder) Last() []string {
	r.t.Helper()
	calls := r.Calls()
	if len(calls) == 0 {
		r.t.Fatal("fake wslc was never called")
	}
	return calls[len(calls)-1]
}
