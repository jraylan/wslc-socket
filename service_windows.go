package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	serviceName        = "wslc-socket"
	serviceDisplayName = "wslc-socket"
	serviceDescription = "Docker Engine API on top of wslc.exe (WSL containers)."

	// localSystem is how the service account is spelled for LocalSystem;
	// the SCM itself wants an empty name for it.
	localSystem = "LocalSystem"
)

// serviceHandler adapts run to the service control manager.
type serviceHandler struct {
	run func(ctx context.Context) error
	// stopTimeout bounds how long Stop waits for run to return.
	stopTimeout time.Duration
}

func (h *serviceHandler) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	const accepts = svc.AcceptStop | svc.AcceptShutdown
	s <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.run(ctx) }()

	s <- svc.Status{State: svc.Running, Accepts: accepts}
	for {
		select {
		case err := <-done:
			// run returned on its own (a listener failed). A non-zero exit
			// code lets the recovery actions restart the service.
			s <- svc.Status{State: svc.StopPending}
			if err != nil {
				slog.Error("service stopped", "err", err)
				return true, 1
			}
			return false, 0

		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				s <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				s <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-done:
				case <-time.After(h.stopTimeout):
					slog.Warn("service did not stop in time", "timeout", h.stopTimeout)
				}
				return false, 0
			default:
				slog.Debug("unexpected service control request", "cmd", c.Cmd)
			}
		}
	}
}

// runAsService is main's path when the SCM started the process. Logs go to
// the Windows Event Log (Application, source "wslc-socket").
func runAsService(o options) error {
	level := setupLogging(o.debug)
	if elog, err := eventlog.Open(serviceName); err == nil {
		defer elog.Close()
		slog.SetDefault(slog.New(slog.NewTextHandler(eventLogWriter{elog}, &slog.HandlerOptions{Level: level})))
	}
	// Without this, wslc reports E_ACCESSDENIED on every container state
	// change it has just made; see grantUserDefaultDacl. Not fatal: reads
	// still work.
	if before, after, err := grantUserDefaultDacl(); err != nil {
		slog.Warn("could not add the user to the token's default DACL; container create/start/stop/rm will report access denied",
			"err", err, "before", before)
	} else {
		slog.Info("token default DACL", "before", before, "after", after)
	}
	err := svc.Run(serviceName, &serviceHandler{
		run:         func(ctx context.Context) error { return run(ctx, o) },
		stopTimeout: 10 * time.Second,
	})
	if err != nil {
		slog.Error("service failed", "err", err)
	}
	return err
}

// eventWriter is the part of *eventlog.Log the writer needs.
type eventWriter interface {
	Info(eid uint32, msg string) error
	Warning(eid uint32, msg string) error
	Error(eid uint32, msg string) error
}

// eventLogWriter receives one slog text record per Write and files it in the
// Event Log under the matching level.
type eventLogWriter struct{ log eventWriter }

func (w eventLogWriter) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	var err error
	switch {
	case strings.Contains(msg, " level=ERROR "):
		err = w.log.Error(1, msg)
	case strings.Contains(msg, " level=WARN "):
		err = w.log.Warning(1, msg)
	default:
		err = w.log.Info(1, msg)
	}
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

const serviceUsage = `Usage:
  wslc-socket service install [-user ACCOUNT] [-- server flags]
  wslc-socket service uninstall
  wslc-socket service start
  wslc-socket service stop

install registers the service to start automatically and run as ACCOUNT
(default: you), using that user's non-elevated wslc session
(-session wslc-cli-<user>) so it sees the same containers as their terminal.
A service running as another account, LocalSystem included, sees a
different set of containers.
Server flags after "--" are the same as when running in a console, e.g.:

  wslc-socket service install -- -linux-engine

All of these need an elevated (administrator) terminal.`

func serviceCommand(args []string) error {
	if len(args) == 0 {
		return errors.New("missing subcommand\n\n" + serviceUsage)
	}
	switch args[0] {
	case "install":
		return installService(args[1:])
	case "uninstall":
		return uninstallService()
	case "start":
		return startService()
	case "stop":
		return stopService()
	case "-h", "-help", "--help", "help":
		fmt.Println(serviceUsage)
		return nil
	default:
		return fmt.Errorf("unknown subcommand %q\n\n%s", args[0], serviceUsage)
	}
}

// installArgs is the parsed command line of `service install`.
type installArgs struct {
	account string
	server  options
}

func parseInstallArgs(args []string, defaultAccount string) (installArgs, error) {
	var ia installArgs
	fs := flag.NewFlagSet("service install", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&ia.account, "user", defaultAccount, `account to run as: DOMAIN\name, .\name, or LocalSystem`)
	if err := fs.Parse(args); err != nil {
		return ia, fmt.Errorf("%w\n\n%s", err, serviceUsage)
	}
	sfs := newFlagSet("server flags", &ia.server)
	sfs.SetOutput(io.Discard)
	if err := sfs.Parse(fs.Args()); err != nil {
		return ia, fmt.Errorf("server flags: %w", err)
	}
	if extra := sfs.Args(); len(extra) > 0 {
		return ia, fmt.Errorf("unexpected arguments: %q", extra)
	}
	return ia, nil
}

// defaultSession is the name wslc gives a user's non-elevated session.
func defaultSession(account string) string {
	name := account
	if i := strings.LastIndex(name, `\`); i >= 0 {
		name = name[i+1:]
	}
	return "wslc-cli-" + name
}

// scmAccount converts the -user value to what CreateService expects.
func scmAccount(account string) (name string, needsPassword bool) {
	switch strings.ToLower(account) {
	case "", "localsystem", `nt authority\system`:
		return "", false
	case `nt authority\localservice`, `nt authority\networkservice`:
		return account, false
	}
	return account, true
}

func installService(args []string) error {
	current := ""
	if u, err := user.Current(); err == nil {
		current = u.Username
	}
	ia, err := parseInstallArgs(args, current)
	if err != nil {
		return err
	}

	// The service starts in System32 with the machine PATH, so pin wslc to
	// the path that works now.
	if ia.server.wsl == "" {
		if p, err := exec.LookPath("wslc.exe"); err == nil {
			ia.server.wsl = p
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return err
	}

	account, needsPassword := scmAccount(ia.account)
	// A service runs with the elevated token, and wslc gives elevated
	// processes their own session (wslc-cli-admin-<user>). Point it at the
	// session the user's terminal uses, unless told otherwise.
	if ia.server.session == "" && needsPassword {
		ia.server.session = defaultSession(account)
	}
	if account == "" {
		fmt.Fprintln(os.Stderr, "warning: LocalSystem has its own wslc session; it won't see the containers of your user.")
	}
	m, err := connectSCM()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	if s, err := m.OpenService(serviceName); err == nil {
		s.Close()
		return fmt.Errorf("service %q is already installed; run `service uninstall` first", serviceName)
	}

	// Ask only once we know the install can go ahead.
	password := ""
	if needsPassword {
		password, err = readPassword(fmt.Sprintf("Password for %s: ", account))
		if err != nil {
			return fmt.Errorf("read password: %w", err)
		}
	}

	if needsPassword {
		if err := grantLogonAsService(account); err != nil {
			return fmt.Errorf("grant %q the right to log on as a service: %w", account, err)
		}
	}

	s, err := m.CreateService(serviceName, exe, mgr.Config{
		DisplayName:      serviceDisplayName,
		Description:      serviceDescription,
		StartType:        mgr.StartAutomatic,
		DelayedAutoStart: true,
		ServiceStartName: account,
		Password:         password,
	}, ia.server.args()...)
	if err != nil {
		return fmt.Errorf("create service: %w", err)
	}
	defer s.Close()

	// Restart after 5s, 30s, then every minute; forget failures after a day.
	err = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
		{Type: mgr.ServiceRestart, Delay: time.Minute},
	}, 24*60*60)
	if err == nil {
		err = s.SetRecoveryActionsOnNonCrashFailures(true)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning: could not set restart-on-failure:", err)
	}

	_ = eventlog.Remove(serviceName)
	if err := eventlog.InstallAsEventCreate(serviceName, eventlog.Error|eventlog.Warning|eventlog.Info); err != nil {
		fmt.Fprintln(os.Stderr, "warning: could not register the event log source:", err)
	}

	runAs := account
	if runAs == "" {
		runAs = localSystem
	}
	fmt.Printf("Installed %q (automatic start) running as %s:\n  %s %s\nStart it now with: %s service start\n",
		serviceName, runAs, exe, strings.Join(ia.server.args(), " "), filepath.Base(exe))
	return nil
}

func uninstallService() error {
	m, err := connectSCM()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("service %q is not installed", serviceName)
	}
	defer s.Close()

	if err := stopAndWait(s); err != nil {
		fmt.Fprintln(os.Stderr, "warning:", err)
	}
	if err := s.Delete(); err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	_ = eventlog.Remove(serviceName)
	fmt.Printf("Removed %q.\n", serviceName)
	return nil
}

func startService() error {
	m, err := connectSCM()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("service %q is not installed", serviceName)
	}
	defer s.Close()
	if err := s.Start(); err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_LOGON_FAILED) {
			return fmt.Errorf("%w: the stored password is wrong or the account can't log on with a password "+
				"(accounts that sign in only with Windows Hello/PIN need a password set); reinstall to change it", err)
		}
		return fmt.Errorf("start service: %w", err)
	}
	fmt.Printf("Started %q. Logs: Event Viewer > Windows Logs > Application, source %q.\n", serviceName, serviceName)
	return nil
}

func stopService() error {
	m, err := connectSCM()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("service %q is not installed", serviceName)
	}
	defer s.Close()
	if err := stopAndWait(s); err != nil {
		return err
	}
	fmt.Printf("Stopped %q.\n", serviceName)
	return nil
}

func stopAndWait(s *mgr.Service) error {
	st, err := s.Query()
	if err != nil {
		return err
	}
	if st.State == svc.Stopped {
		return nil
	}
	if _, err := s.Control(svc.Stop); err != nil {
		return fmt.Errorf("stop service: %w", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for st.State != svc.Stopped {
		if time.Now().After(deadline) {
			return errors.New("timed out waiting for the service to stop")
		}
		time.Sleep(300 * time.Millisecond)
		if st, err = s.Query(); err != nil {
			return err
		}
	}
	return nil
}

func connectSCM() (*mgr.Mgr, error) {
	m, err := mgr.Connect()
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return nil, errors.New("access denied: run this from an elevated (administrator) terminal")
	}
	return m, err
}

// readPassword prompts on stderr and reads a line from stdin without echo
// when stdin is a console; piped input is read as is.
func readPassword(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	h := windows.Handle(os.Stdin.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) == nil {
		if err := windows.SetConsoleMode(h, mode&^windows.ENABLE_ECHO_INPUT); err == nil {
			defer windows.SetConsoleMode(h, mode)
			defer fmt.Fprintln(os.Stderr)
		}
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
