package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"adv/internal/logging"
)

func TestRecoveryAndLogging(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelError}))
	h := HTTP(logger, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "8")
		w.Header().Set("Content-Encoding", "gzip")
		panic("private-panic")
	}))
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/test?token=private-query", nil)
	r.Header.Set("Authorization", "Bearer private-token")
	h.ServeHTTP(w, r)
	if w.Code != http.StatusInternalServerError || w.Header().Get("X-Request-ID") == "" {
		t.Fatalf("response: %d", w.Code)
	}
	if w.Header().Get("Content-Length") != "" || w.Header().Get("Content-Encoding") != "" {
		t.Fatal("error response kept the original entity headers")
	}
	if got := strings.TrimSpace(w.Body.String()); got != `{"code":500,"data":null,"message":"服务内部错误","trace_id":""}` {
		t.Fatalf("unexpected error response: %s", got)
	}
	var event struct {
		RequestID string `json:"request_id"`
		Panic     struct{ Type, Stack string }
	}
	if err := json.NewDecoder(bytes.NewReader(logs.Bytes())).Decode(&event); err != nil {
		t.Fatal(err)
	}
	if event.RequestID != w.Header().Get("X-Request-ID") || event.Panic.Type != "string" ||
		!strings.Contains(event.Panic.Stack, "TestRecoveryAndLogging") || !strings.Contains(event.Panic.Stack, "http_test.go:") {
		t.Fatalf("missing panic diagnostics: %+v", event)
	}
	for _, secret := range []string{"private-panic", "private-query", "private-token"} {
		if strings.Contains(logs.String()+w.Body.String(), secret) {
			t.Fatalf("secret leaked: %s", secret)
		}
	}
	if !strings.Contains(logs.String(), `"status":500`) {
		t.Fatal("status was not logged")
	}
}

func TestPanicAfterResponseStarted(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := HTTP(logger, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("partial"))
		panic("private-panic")
	}))
	w := httptest.NewRecorder()
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Fatal("expected aborted response")
		}
		if w.Body.String() != "partial" || !strings.Contains(logs.String(), `"aborted":true`) {
			t.Fatal("partial response was not aborted cleanly")
		}
		if !strings.Contains(logs.String(), `"status":202`) || !strings.Contains(logs.String(), "request panic") || strings.Contains(logs.String(), "private-panic") {
			t.Fatalf("unexpected logs: %s", &logs)
		}
	}()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/test", nil))
}

func TestExplicitAbort(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := HTTP(logger, nil, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	w := httptest.NewRecorder()
	defer func() {
		if recover() != http.ErrAbortHandler || w.Body.Len() != 0 {
			t.Fatal("expected net/http to handle the abort without a JSON response")
		}
		if strings.Contains(logs.String(), "request panic") || !strings.Contains(logs.String(), `"aborted":true`) {
			t.Fatalf("unexpected abort log: %s", &logs)
		}
	}()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/test", nil))
}

func TestPanicAfterFlush(t *testing.T) {
	h := HTTP(slog.New(slog.DiscardHandler), nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Fatal(err)
		}
		panic("after flush")
	}))
	w := httptest.NewRecorder()
	defer func() {
		if recover() != http.ErrAbortHandler || !w.Flushed || w.Body.Len() != 0 {
			t.Fatal("expected an abort without appending JSON after flushing headers")
		}
	}()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/test", nil))
}

func TestRequestLogger(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	h := HTTP(logger, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logging.FromContext(r.Context()).Info("business")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api?token=private-query", strings.NewReader("private-body"))
	r.RemoteAddr = "192.0.2.8:1234"
	r.Header.Set("User-Agent", "TestClient/1.0")
	h.ServeHTTP(w, r)
	id := w.Header().Get("X-Request-ID")
	if id == "" || strings.Contains(output.String(), "private-") {
		t.Fatalf("missing ID or sensitive content logged: %s", &output)
	}
	decoder := json.NewDecoder(&output)
	for _, want := range []struct{ msg, level string }{{"business", "INFO"}, {"http request", "WARN"}} {
		var record struct {
			RequestID  string `json:"request_id"`
			ClientIP   string `json:"client_ip"`
			UserAgent  string `json:"user_agent_original"`
			Msg, Level string
		}
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		if record.RequestID != id || record.Msg != want.msg || record.Level != want.level ||
			record.ClientIP != "192.0.2.8" || record.UserAgent != "TestClient/1.0" {
			t.Fatalf("unexpected record: %+v", record)
		}
	}
}
