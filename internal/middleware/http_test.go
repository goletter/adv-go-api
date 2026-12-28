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
	h := HTTP(logger, nil, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("private-panic") }))
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/test?token=private-query", nil)
	r.Header.Set("Authorization", "Bearer private-token")
	h.ServeHTTP(w, r)
	if w.Code != http.StatusInternalServerError || w.Header().Get("X-Request-ID") == "" {
		t.Fatalf("response: %d", w.Code)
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
		panic("private-panic")
	}))
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Fatal("expected aborted response")
		}
		if !strings.Contains(logs.String(), `"status":202`) || !strings.Contains(logs.String(), "request panic") || strings.Contains(logs.String(), "private-panic") {
			t.Fatalf("unexpected logs: %s", &logs)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/test", nil))
}

func TestRequestLogger(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	h := HTTP(logger, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logging.FromContext(r.Context()).Info("business")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api?token=private-query", strings.NewReader("private-body")))
	id := w.Header().Get("X-Request-ID")
	if id == "" || strings.Contains(output.String(), "private-") {
		t.Fatalf("missing ID or sensitive content logged: %s", &output)
	}
	decoder := json.NewDecoder(&output)
	for _, want := range []struct{ msg, level string }{{"business", "INFO"}, {"http request", "WARN"}} {
		var record struct {
			RequestID  string `json:"request_id"`
			Msg, Level string
		}
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		if record.RequestID != id || record.Msg != want.msg || record.Level != want.level {
			t.Fatalf("unexpected record: %+v", record)
		}
	}
}
