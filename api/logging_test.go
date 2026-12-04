package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jraylan/wslc-socket/internal/fakewslc"
)

func captureLogs(t *testing.T, level slog.Level) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: level})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestRequestLoggerServerErrorIncludesMessage(t *testing.T) {
	logs := captureLogs(t, slog.LevelInfo)
	s, _ := newTestServer(t, fakewslc.Fake{Stderr: "engine unavailable", ExitCode: 1})

	do(s, http.MethodGet, "/v1.57/containers/json?all=1", "")

	out := logs.String()
	for _, want := range []string{"level=ERROR", "request failed", "status=500", "path=/v1.57/containers/json", `query="all=1"`, "engine unavailable"} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q:\n%s", want, out)
		}
	}
}

func TestRequestLoggerQuietAtInfo(t *testing.T) {
	logs := captureLogs(t, slog.LevelInfo)
	s, _ := newTestServer(t, fakewslc.Fake{})

	do(s, http.MethodGet, "/_ping", "")
	do(s, http.MethodGet, "/v1.57/no/such/route", "")

	if logs.Len() != 0 {
		t.Errorf("expected no output at info level, got:\n%s", logs)
	}
}

func TestRequestLoggerDebug(t *testing.T) {
	logs := captureLogs(t, slog.LevelDebug)
	s, _ := newTestServer(t, fakewslc.Fake{Stdout: "[]"})

	do(s, http.MethodGet, "/v1.57/containers/json", "")

	out := logs.String()
	for _, want := range []string{`msg=wslc`, `args="[container ls --format json]"`, "msg=request", "status=200"} {
		if !strings.Contains(out, want) {
			t.Errorf("debug log missing %q:\n%s", want, out)
		}
	}
}

func TestPanicIsLoggedAndReturns500(t *testing.T) {
	logs := captureLogs(t, slog.LevelInfo)
	s, _ := newTestServer(t, fakewslc.Fake{})
	s.engine.GET("/boom", func(*gin.Context) { panic("kaboom") })

	w := do(s, http.MethodGet, "/boom", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", w.Code)
	}
	if out := logs.String(); !strings.Contains(out, "panic in handler") || !strings.Contains(out, "kaboom") {
		t.Errorf("panic not logged:\n%s", out)
	}
}

func TestErrorMessage(t *testing.T) {
	cases := map[string]string{
		"":                      "",
		`{"message":"no such"}`: "no such",
		"plain failure\n":       "plain failure",
		`{"other":"x"}`:         `{"other":"x"}`,
	}
	for in, want := range cases {
		if got := errorMessage([]byte(in)); got != want {
			t.Errorf("errorMessage(%q) = %q, want %q", in, got, want)
		}
	}
}
