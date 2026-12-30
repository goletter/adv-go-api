package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAccessLogFields(t *testing.T) {
	const (
		agent  = `Example/1.0 (test; "mobile")`
		body   = `{"code":"123","password":"private-password"}`
		result = `{"ok":true}`
	)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, result)
	})
	r := httptest.NewRequest("POST", "http://api.example.org/items/42?token=private-token", strings.NewReader(body))
	r.RemoteAddr = "192.0.2.1:5678"
	r.Header.Set("X-Forwarded-For", "203.0.113.1, 2001:db8::1")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("User-Agent", agent)
	r.Header.Set("Referer", "https://user:private-pass@example.org:8443/private-path?q=private-query#private-fragment")
	r.Header.Set("Authorization", "Bearer private-key")
	r.Header.Set("Cookie", "session=private-cookie")
	HTTPWithProxyHops(logger, nil, mux, 1).ServeHTTP(httptest.NewRecorder(), r)

	var event map[string]any
	if err := json.Unmarshal(logs.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"client_ip": "2001:db8::1", "peer_ip": "192.0.2.1", "user_agent_original": agent,
		"host": "api.example.org", "scheme": "https", "http_version": "HTTP/1.1",
		"referer_origin": "https://example.org:8443", "route": "/items/{id}",
		"method": "POST", "path": "/items/42", "status": float64(http.StatusCreated),
		"request_body_bytes": float64(len(body)), "response_body_bytes": float64(len(result)),
	} {
		if got := event[key]; got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	ns, nsOK := event["duration"].(float64)
	ms, msOK := event["duration_ms"].(float64)
	if !nsOK || !msOK || ms != ns/1e6 {
		t.Errorf("inconsistent duration: %v ns, %v ms", ns, ms)
	}
	if strings.Contains(logs.String(), "private-") || !strings.Contains(logs.String(), redacted) {
		t.Fatal("sensitive content leaked or redaction missing")
	}
}

func TestRequestSource(t *testing.T) {
	for _, tc := range []struct {
		name           string
		hops           int
		forwarded      []string
		client, scheme string
	}{
		{"direct", 0, []string{"198.51.100.1"}, "192.0.2.1", "http"},
		{"one proxy", 1, []string{"spoof, 198.51.100.1"}, "198.51.100.1", "https"},
		{"two proxies", 2, []string{"spoof, 2001:db8::1", "198.51.100.1"}, "2001:db8::1", "https"},
		{"short chain", 2, []string{"198.51.100.1"}, "192.0.2.1", "http"},
		{"invalid hop", 2, []string{"198.51.100.1, unknown"}, "192.0.2.1", "http"},
		{"missing address", 1, nil, "192.0.2.1", "http"},
		{"empty hop", 1, []string{"198.51.100.1,"}, "192.0.2.1", "http"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = "[::ffff:192.0.2.1]:1234"
			r.Header.Set("X-Real-IP", "203.0.113.1")
			r.Header.Set("X-Forwarded-Proto", "https")
			for _, value := range tc.forwarded {
				r.Header.Add("X-Forwarded-For", value)
			}
			client, peer, scheme := requestSource(r, tc.hops)
			if client != tc.client || peer != "192.0.2.1" || scheme != tc.scheme {
				t.Fatalf("client = %q, peer = %q, scheme = %q", client, peer, scheme)
			}
		})
	}
}

func TestDirectTLSAndOversizedHeaders(t *testing.T) {
	var logs bytes.Buffer
	r := httptest.NewRequest("GET", "https://example.org/", nil)
	r.RemoteAddr = "[2001:db8::5]:443"
	r.Header.Set("User-Agent", strings.Repeat("x", maxLogHeaderBytes+1))
	r.Header.Set("Referer", "/private-path")
	r.Header.Set("X-Forwarded-Proto", "http")
	HTTP(slog.New(slog.NewJSONHandler(&logs, nil)), nil, http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), r)
	var event map[string]any
	if err := json.Unmarshal(logs.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	if event["client_ip"] != "2001:db8::5" || event["scheme"] != "https" ||
		event["user_agent_original"] != omitted || event["referer_origin"] != omitted {
		t.Fatalf("unexpected log fields: %v", event)
	}
}
