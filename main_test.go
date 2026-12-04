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

func TestListenEndpointNamedPipe(t *testing.T) {
	name := fmt.Sprintf("wslc-socket-test-%d", time.Now().UnixNano())
	want := `\\.\pipe\` + name

	for _, endpoint := range []string{want, "npipe:////./pipe/" + name} {
		t.Run(endpoint, func(t *testing.T) {
			ln, resolved, err := listenEndpoint(endpoint)
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			if resolved != want {
				t.Errorf("resolved = %q, want %q", resolved, want)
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
				t.Fatalf("dial %s: %v", want, err)
			}
			conn.Close()
			if err := <-accepted; err != nil {
				t.Fatalf("accept: %v", err)
			}
		})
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
