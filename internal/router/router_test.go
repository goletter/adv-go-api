package router

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"adv/internal/handler"
	"adv/internal/service"
	"adv/pkg/proxypool"
)

func testRouter(pool *proxypool.Pool, adminToken string) http.Handler {
	return New(slog.New(slog.DiscardHandler), nil, adminToken, Handlers{
		Proxies: handler.NewProxy(service.NewProxyService(pool)),
	})
}

func request(router http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestRouteBoundaries(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{})
	router := testRouter(pool, "secret")
	for _, tc := range []struct {
		method, path, token string
		status              int
		code                string
	}{
		{"GET", "/healthz", "", 200, "ok"},
		{"GET", "/missing", "", 404, "not_found"},
		{"GET", "/api/v1/proxies", "", 401, "unauthorized"},
		{"DELETE", "/api/v1/proxies/1", "wrong", 401, "unauthorized"},
		{"DELETE", "/api/v1/proxies/0", "secret", 400, "invalid_id"},
		{"GET", "/api/v2/proxies", "", 401, "unauthorized"},
		{"POST", "/api/v2/proxies", "wrong", 401, "unauthorized"},
		{"DELETE", "/api/v2/proxies/1", "", 401, "unauthorized"},
		{"DELETE", "/api/v2/proxies/0", "secret", 400, "invalid_id"},
		{"GET", "/api/v2/missing", "", 401, "unauthorized"},
		{"GET", "/api/v2/missing", "secret", 404, ""},
		{"GET", "/api/v3/proxies", "secret", 404, ""},
		{"PATCH", "/api/v1/proxies", "", 401, "unauthorized"},
		{"PATCH", "/api/v1/proxies", "secret", 405, ""},
		{"PATCH", "/api/v2/proxies", "secret", 405, ""},
	} {
		t.Run(tc.method+" "+tc.path+" "+tc.code, func(t *testing.T) {
			w := request(router, tc.method, tc.path, "", tc.token)
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
			if w.Header().Get("X-Request-ID") == "" {
				t.Error("missing request ID")
			}
			if tc.code != "" {
				var result struct{ Code string }
				if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != tc.code {
					t.Fatalf("unexpected JSON: %s", w.Body)
				}
			}
			if (w.Header().Get("Cache-Control") == "no-store") != strings.HasPrefix(tc.path, "/api/") {
				t.Errorf("unexpected Cache-Control: %q", w.Header().Get("Cache-Control"))
			}
			if tc.status == 401 && w.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Error("missing Bearer challenge")
			}
			if tc.status == 405 && w.Header().Get("Allow") != "GET, HEAD, POST" {
				t.Errorf("unexpected Allow: %q", w.Header().Get("Allow"))
			}
		})
	}
}

func TestManagementDisabled(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{})
	router := testRouter(pool, "")
	for _, path := range []string{"/api/v1/proxies", "/api/v2/proxies"} {
		if w := request(router, "GET", path, "", "anything"); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("management enabled without token on %s", path)
		}
	}
	if w := request(router, "GET", "/healthz", "", ""); w.Code != http.StatusOK {
		t.Fatal("health requires authentication")
	}
}
