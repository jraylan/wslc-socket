package main

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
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
	name := fmt.Sprintf("wsl3-socket-test-%d", time.Now().UnixNano())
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
