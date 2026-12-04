package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"
)

// drive runs h.Execute with fake SCM channels and returns them.
func drive(h *serviceHandler) (chan svc.ChangeRequest, chan svc.Status, chan [2]any) {
	r := make(chan svc.ChangeRequest)
	s := make(chan svc.Status, 16)
	res := make(chan [2]any, 1)
	go func() {
		ec, code := h.Execute(nil, r, s)
		res <- [2]any{ec, code}
	}()
	return r, s, res
}

func waitState(t *testing.T, s chan svc.Status, want svc.State) svc.Status {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case st := <-s:
			if st.State == want {
				return st
			}
		case <-timeout:
			t.Fatalf("never reached state %d", want)
		}
	}
}

func TestServiceStopCancelsRun(t *testing.T) {
	cancelled := make(chan struct{})
	h := &serviceHandler{stopTimeout: 5 * time.Second, run: func(ctx context.Context) error {
		<-ctx.Done()
		close(cancelled)
		return nil
	}}
	r, s, res := drive(h)

	st := waitState(t, s, svc.Running)
	if st.Accepts&svc.AcceptStop == 0 || st.Accepts&svc.AcceptShutdown == 0 {
		t.Errorf("Accepts = %v, want stop and shutdown", st.Accepts)
	}

	r <- svc.ChangeRequest{Cmd: svc.Interrogate, CurrentStatus: st}
	if got := <-s; got.State != svc.Running {
		t.Errorf("interrogate answered %v", got.State)
	}

	r <- svc.ChangeRequest{Cmd: svc.Stop}
	waitState(t, s, svc.StopPending)
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("run's context was not cancelled")
	}
	if got := <-res; got[0] != false || got[1] != uint32(0) {
		t.Errorf("Execute returned %v, want clean exit", got)
	}
}

func TestServiceShutdownStopsToo(t *testing.T) {
	h := &serviceHandler{stopTimeout: 5 * time.Second, run: func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	}}
	r, s, res := drive(h)
	waitState(t, s, svc.Running)
	r <- svc.ChangeRequest{Cmd: svc.Shutdown}
	select {
	case <-res:
	case <-time.After(5 * time.Second):
		t.Fatal("Execute did not return on shutdown")
	}
}

// A failing run must end with a service-specific exit code, so the recovery
// actions restart it.
func TestServiceRunFailureReportsExitCode(t *testing.T) {
	h := &serviceHandler{stopTimeout: time.Second, run: func(context.Context) error {
		return errors.New("listen on \\\\.\\pipe\\docker_engine: access denied")
	}}
	_, s, res := drive(h)
	select {
	case got := <-res:
		if got[0] != true || got[1] != uint32(1) {
			t.Errorf("Execute returned %v, want (true, 1)", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Execute did not return after run failed")
	}
	waitState(t, s, svc.StopPending)
}

func TestServiceStopTimeout(t *testing.T) {
	h := &serviceHandler{stopTimeout: 100 * time.Millisecond, run: func(context.Context) error {
		select {} // ignores cancellation
	}}
	r, s, res := drive(h)
	waitState(t, s, svc.Running)
	r <- svc.ChangeRequest{Cmd: svc.Stop}
	select {
	case <-res:
	case <-time.After(5 * time.Second):
		t.Fatal("Execute waited past stopTimeout")
	}
}

type fakeEventLog struct{ info, warn, err []string }

func (f *fakeEventLog) Info(_ uint32, m string) error    { f.info = append(f.info, m); return nil }
func (f *fakeEventLog) Warning(_ uint32, m string) error { f.warn = append(f.warn, m); return nil }
func (f *fakeEventLog) Error(_ uint32, m string) error   { f.err = append(f.err, m); return nil }

func TestEventLogWriterLevels(t *testing.T) {
	f := &fakeEventLog{}
	w := eventLogWriter{f}
	for _, line := range []string{
		"time=x level=INFO msg=listening endpoint=a\n",
		"time=x level=WARN msg=\"wslc not found\"\n",
		"time=x level=ERROR msg=\"request failed\"\n",
		"time=x level=DEBUG msg=wslc\n",
	} {
		if n, err := w.Write([]byte(line)); err != nil || n != len(line) {
			t.Fatalf("Write(%q) = %d, %v", line, n, err)
		}
	}
	if len(f.info) != 2 || len(f.warn) != 1 || len(f.err) != 1 {
		t.Fatalf("info=%q warn=%q err=%q", f.info, f.warn, f.err)
	}
	if strings.HasSuffix(f.info[0], "\n") {
		t.Error("trailing newline not trimmed")
	}
}

func TestParseInstallArgs(t *testing.T) {
	ia, err := parseInstallArgs([]string{"-user", `.\builder`, "--", "-linux-engine", "-addr", "tcp://127.0.0.1:2375"}, `PC\me`)
	if err != nil {
		t.Fatal(err)
	}
	if ia.account != `.\builder` {
		t.Errorf("account = %q", ia.account)
	}
	want := []string{"-addr", "tcp://127.0.0.1:2375", "-linux-engine"}
	if got := ia.server.args(); !slices.Equal(got, want) {
		t.Errorf("server args = %q, want %q", got, want)
	}

	ia, err = parseInstallArgs(nil, `PC\me`)
	if err != nil || ia.account != `PC\me` || ia.server.addr != defaultPipeURI {
		t.Errorf("defaults: %+v, %v", ia, err)
	}

	for _, bad := range [][]string{
		{"--", "-no-such-flag"},
		{"-bogus"},
		{"--", "-debug", "stray"},
	} {
		if _, err := parseInstallArgs(bad, "x"); err == nil {
			t.Errorf("parseInstallArgs(%q) accepted bad input", bad)
		}
	}
}

func TestOptionsArgsRoundTrip(t *testing.T) {
	in := options{addr: `\\.\pipe\x`, linuxEngine: true, wsl: `C:\Program Files\WSL\wslc.exe`, debug: true}
	var out options
	if err := newFlagSet("t", &out).Parse(in.args()); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Errorf("round trip: got %+v, want %+v", out, in)
	}
}

func TestSCMAccount(t *testing.T) {
	cases := []struct {
		in       string
		name     string
		password bool
	}{
		{"LocalSystem", "", false},
		{`NT AUTHORITY\SYSTEM`, "", false},
		{`NT AUTHORITY\LocalService`, `NT AUTHORITY\LocalService`, false},
		{`PC\me`, `PC\me`, true},
		{`.\builder`, `.\builder`, true},
	}
	for _, tc := range cases {
		name, pw := scmAccount(tc.in)
		if name != tc.name || pw != tc.password {
			t.Errorf("scmAccount(%q) = %q, %v; want %q, %v", tc.in, name, pw, tc.name, tc.password)
		}
	}
}

func TestServiceCommandDispatch(t *testing.T) {
	if err := serviceCommand(nil); err == nil || !strings.Contains(err.Error(), "missing subcommand") {
		t.Errorf("no args: %v", err)
	}
	if err := serviceCommand([]string{"restart"}); err == nil || !strings.Contains(err.Error(), "unknown subcommand") {
		t.Errorf("unknown: %v", err)
	}
	if err := serviceCommand([]string{"install", "--", "-nope"}); err == nil || !strings.Contains(err.Error(), "server flags") {
		t.Errorf("bad server flag should fail before touching the SCM: %v", err)
	}
}

func TestStartWithoutAdmin(t *testing.T) {
	m, err := connectSCM()
	if err == nil {
		m.Disconnect()
		t.Skip("running elevated; nothing to check")
	}
	if !strings.Contains(err.Error(), "administrator") {
		t.Errorf("error = %v, want a hint to use an elevated terminal", err)
	}
}

func TestDefaultSession(t *testing.T) {
	for in, want := range map[string]string{
		`DESKTOP02\jeffe_l2va6yl`: "wslc-cli-jeffe_l2va6yl",
		`.\builder`:               "wslc-cli-builder",
		"plain":                   "wslc-cli-plain",
	} {
		if got := defaultSession(in); got != want {
			t.Errorf("defaultSession(%q) = %q, want %q", in, got, want)
		}
	}
}
