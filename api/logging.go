package api

import (
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// maxCapturedBody bounds how much of an error response is kept for the log.
const maxCapturedBody = 2048

// errorBodyWriter keeps the start of the response body once the status is an
// error, so the log line can say why a request failed.
type errorBodyWriter struct {
	gin.ResponseWriter
	body []byte
}

func (w *errorBodyWriter) Write(b []byte) (int, error) {
	if w.Status() >= 400 && len(w.body) < maxCapturedBody {
		n := min(len(b), maxCapturedBody-len(w.body))
		w.body = append(w.body, b[:n]...)
	}
	return w.ResponseWriter.Write(b)
}

// requestLogger logs server errors at error level and everything else at
// debug level. Client errors (404 for a missing container or file) are
// routine for Docker clients that probe before acting, so they stay quiet.
func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		w := &errorBodyWriter{ResponseWriter: c.Writer}
		c.Writer = w
		c.Next()

		status := w.Status()
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"took", time.Since(start),
		}
		if q := c.Request.URL.RawQuery; q != "" {
			attrs = append(attrs, "query", q)
		}
		if msg := errorMessage(w.body); msg != "" {
			attrs = append(attrs, "error", msg)
		}

		switch {
		case status >= 500:
			slog.Error("request failed", attrs...)
		default:
			slog.Debug("request", attrs...)
		}
	}
}

// errorMessage pulls "message" out of a Docker-style error body, falling back
// to the raw text.
func errorMessage(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil && e.Message != "" {
		return e.Message
	}
	return strings.TrimSpace(string(body))
}
