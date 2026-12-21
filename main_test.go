package main

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func TestListenEndpointTCP(t *testing.T) {
	for _, endpoint := range []string{"tcp://127.0.0.1:0", "127.0.0.1:0"} {
		t.Run(endpoint, func(t *testing.T) {
			ln, resolved, err := listenEndpoint(endpoint)
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			if resolved != "127.0.0.1:0" {
				t.Errorf("resolved = %q, want 127.0.0.1:0", resolved)
			}
			if _, ok := ln.Addr().(*net.TCPAddr); !ok {
				t.Errorf("listener is %T, want TCP", ln.Addr())
			}
		})
	}
}

func TestListenEndpointBadTCP(t *testing.T) {
	if _, _, err := listenEndpoint("tcp://not-a-host:99999"); err == nil {
		t.Fatal("expected an error for an invalid address")
	}
}

// acceptTimeout bounds how long a test waits for a client to be accepted. The
// windows-latest runners sometimes complete the client's CreateFile while the
// listener's overlapped ConnectNamedPipe never reports the connection, which
// leaves Accept blocked forever and hangs the whole run until go test's own
// timeout. go-winio v0.6.4 is the latest and still behaves this way.
const acceptTimeout = 10 * time.Second

func TestListenEndpointNamedPipe(t *testing.T) {
	for _, tc := range []struct{ name, scheme string }{{"pipe-path", ""}, {"npipe-uri", "npipe:"}} {
		t.Run(tc.name, func(t *testing.T) {
			var lastErr error
			for attempt := 0; attempt < 3; attempt++ {
				name := fmt.Sprintf("wslc-socket-test-%d-%d", time.Now().UnixNano(), attempt)
				want := `\\.\pipe\` + name
				endpoint := tc.scheme + "////./pipe/" + name
				if tc.scheme == "" {
					endpoint = want
				}
				lastErr = checkPipeEndpoint(endpoint, want)
				if lastErr == nil {
					break
				}
				t.Logf("attempt %d on %s: %v", attempt+1, want, lastErr)
			}
			if lastErr != nil {
				t.Fatal(lastErr)
			}
		})
	}
}

func checkPipeEndpoint(endpoint, want string) error {
	ln, resolved, err := listenEndpoint(endpoint)
	if err != nil {
		return fmt.Errorf("listen %s: %w", endpoint, err)
	}
	defer ln.Close()
	if resolved != want {
		return fmt.Errorf("resolved = %q, want %q", resolved, want)
	}

	accepted := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			c.Close()
		}
		accepted <- err
	}()

	timeout := 2 * time.Second
	conn, err := winio.DialPipe(want, &timeout)
	if err != nil {
		return fmt.Errorf("dial %s: %w", want, err)
	}
	conn.Close()

	select {
	case err := <-accepted:
		if err != nil {
			return fmt.Errorf("accept: %w", err)
		}
		return nil
	case <-time.After(acceptTimeout):
		return fmt.Errorf("accept: no connection within %s", acceptTimeout)
	}
}

func TestVersionDefault(t *testing.T) {
	if strings.TrimSpace(version) == "" {
		t.Fatal("version must have a non-empty default")
	}
}

// The pipe must carry an explicit DACL naming the process user. With the
// default DACL a service's pipe only admits the service's logon session, and
// the user's own terminal gets "permission denied".
func TestPipeDACLGrantsProcessUser(t *testing.T) {
	name := fmt.Sprintf(`\\.\pipe\wslc-socket-acl-%d`, time.Now().UnixNano())
	ln, _, err := listenEndpoint(name)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	// Reading the DACL opens the pipe as a client, which needs a pending Accept.
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	time.Sleep(50 * time.Millisecond)

	sd, err := windows.GetNamedSecurityInfo(name, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("read pipe security: %v", err)
	}
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	// Windows prints well-known accounts by alias, e.g. the built-in
	// Administrator (RID 500, which CI runners use) as "LA" instead of its
	// SID, so ask it how it spells the process user.
	owner, err := windows.SecurityDescriptorFromString("O:" + tu.User.Sid.String())
	if err != nil {
		t.Fatal(err)
	}
	trustee := strings.TrimPrefix(owner.String(), "O:")

	got := sd.String()
	for _, want := range []string{"D:P", ";;;SY)", ";;;BA)", ";;;" + trustee + ")"} {
		if !strings.Contains(got, want) {
			t.Errorf("pipe DACL %q lacks %q", got, want)
		}
	}
}

func TestBuildInfoUsesLdflags(t *testing.T) {
	prevV, prevT := version, buildTime
	version, buildTime = "v1.1.0", "2026-12-04T03:00:00Z"
	t.Cleanup(func() { version, buildTime = prevV, prevT })

	b := buildInfo()
	if b.Version != "v1.1.0" || b.Time != "2026-12-04T03:00:00Z" {
		t.Errorf("buildInfo() = %+v", b)
	}
}
