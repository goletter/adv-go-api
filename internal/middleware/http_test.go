package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecoveryAndLogging(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := HTTP(logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("private-panic") }))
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
