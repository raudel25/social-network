package controllers

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"social-network-api/internal/models"
	"social-network-api/internal/pkg"

	"github.com/gin-gonic/gin"
)

// captureLogs sends slog to a buffer for the test and returns the lines it
// logs, decoded.
func captureLogs(t *testing.T) func() []map[string]any {
	t.Helper()

	buffer := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return func() []map[string]any {
		var lines []map[string]any
		for _, line := range strings.Split(strings.TrimSpace(buffer.String()), "\n") {
			var entry map[string]any
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatalf("not a JSON log line: %q", line)
			}
			lines = append(lines, entry)
		}
		return lines
	}
}

func loggedRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestLogger(), Recovery())

	r.GET("/ok", func(c *gin.Context) {
		c.Set(jwtContextKey, &models.JWTDto{ID: 7})
		pkg.NewSingleOkSingle().Response(c)
	})
	r.GET("/fails", func(c *gin.Context) {
		pkg.NewInternalError[interface{}](errors.New("connection refused")).Response(c)
	})
	r.GET("/panics", func(c *gin.Context) {
		panic("boom")
	})

	return r
}

func serve(r *gin.Engine, path string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for key, values := range header {
		req.Header[key] = values
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestRequestLogLine(t *testing.T) {
	logs := captureLogs(t)

	w := serve(loggedRouter(), "/ok?token=secret", http.Header{"X-Request-Id": {"abc-123"}})

	if w.Header().Get("X-Request-ID") != "abc-123" {
		t.Fatalf("the request id was not returned: %q", w.Header().Get("X-Request-ID"))
	}

	entry := logs()[0]
	want := map[string]any{"msg": "request", "level": "INFO", "request_id": "abc-123", "method": "GET", "path": "/ok", "status": 200.0, "user_id": 7.0}
	for key, value := range want {
		if entry[key] != value {
			t.Errorf("%s: expected %v, got %v", key, value, entry[key])
		}
	}
	if encoded, _ := json.Marshal(logs()); strings.Contains(string(encoded), "secret") {
		t.Fatalf("the query string was logged: %s", encoded)
	}
}

func TestRequestIDIsGeneratedWhenMissingOrUnsafe(t *testing.T) {
	r := loggedRouter()
	captureLogs(t)

	for _, header := range []http.Header{{}, {"X-Request-Id": {"bad id\n{\"injected\":1}"}}} {
		id := serve(r, "/ok", header).Header().Get("X-Request-ID")
		if len(id) != 36 {
			t.Errorf("expected a generated uuid, got %q", id)
		}
	}
}

func TestInternalErrorsAreLoggedNotSent(t *testing.T) {
	logs := captureLogs(t)

	w := serve(loggedRouter(), "/fails", nil)

	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "connection refused") {
		t.Fatalf("the client got %d: %s", w.Code, w.Body.String())
	}
	entry := logs()[0]
	if entry["level"] != "ERROR" || !strings.Contains(entry["error"].(string), "connection refused") {
		t.Fatalf("the cause was not logged: %v", entry)
	}
}

func TestPanicsAreLoggedWithTheirStack(t *testing.T) {
	logs := captureLogs(t)

	w := serve(loggedRouter(), "/panics", nil)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	entry := logs()[0]
	if !strings.Contains(entry["error"].(string), "panic: boom") || !strings.Contains(entry["error"].(string), "request_logger_test.go") {
		t.Fatalf("expected the panic and its stack, got %v", entry["error"])
	}
}
