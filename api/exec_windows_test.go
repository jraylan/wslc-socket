//go:build windows

package api

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"github.com/jraylan/wslc-socket/internal/fakewslc"
	"github.com/jraylan/wslc-socket/storage"
	"golang.org/x/sys/windows"
)

// Message-mode named pipes deliver a zero-byte EOF message on CloseWrite so
// clients using Windows ReadFile directly (such as docker-java's NamedPipeSocket)
// observe clean EOF (n==0, err==nil) instead of ERROR_BROKEN_PIPE.
func TestExecStartNamedPipeMessageModeCleanEOF(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{})
	execID := s.Store.RegisterExec(storage.ExecConfig{
		Container: "job", Cmd: []string{"cat"}, AttachStdin: true, AttachStdout: true, AttachStderr: true,
	})
	pipePath := fmt.Sprintf(`\\.\pipe\wslc-exec-eof-%d-%d`, os.Getpid(), time.Now().UnixNano())
	ln, err := winio.ListenPipe(pipePath, &winio.PipeConfig{MessageMode: true})
	if err != nil {
		t.Fatalf("ListenPipe: %v", err)
	}
	srv := &http.Server{Handler: s.engine}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close(); _ = ln.Close() })

	// Open the pipe with raw Win32 CreateFile like Java's AsynchronousFileChannel.
	// Retry briefly until srv.Serve enters Accept and opens the first instance.
	pathUTF16, _ := windows.UTF16PtrFromString(pipePath)
	var h windows.Handle
	for range 50 {
		h, err = windows.CreateFile(pathUTF16, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("CreateFile(%s): %v", pipePath, err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })

	req := "POST /v1.57/exec/" + execID + "/start HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: 2\r\n\r\n{}"
	var written uint32
	if err := windows.WriteFile(h, []byte(req), &written, nil); err != nil {
		t.Fatalf("write request: %v", err)
	}
	// Read the 101 UPGRADED response header.
	buf := make([]byte, 512)
	var read uint32
	if err := windows.ReadFile(h, buf, &read, nil); err != nil {
		t.Fatalf("read header: %v", err)
	}
	if !strings.HasPrefix(string(buf[:read]), "HTTP/1.1 101") {
		t.Fatalf("header = %q", string(buf[:read]))
	}
	// Send stdin payload, then a 0-byte CloseWrite message so fakewslc's io.ReadAll(os.Stdin) completes.
	if err := windows.WriteFile(h, []byte("payload-bytes"), &written, nil); err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	if err := windows.WriteFile(h, []byte{}, &written, nil); err != nil {
		t.Fatalf("write stdin EOF: %v", err)
	}
	// Expect a clean 0-byte ReadFile completion (EOF), NOT ERROR_BROKEN_PIPE.
	if err := windows.ReadFile(h, buf, &read, nil); err != nil || read != 0 {
		t.Fatalf("ReadFile at exec end: n=%d err=%v, want n=0 err=nil (clean 0-byte EOF)", read, err)
	}
	if got := string(rec.LastStdin()); got != "payload-bytes" {
		t.Errorf("stdin = %q, want payload-bytes", got)
	}
}
