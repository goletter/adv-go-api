package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"adv/internal/service"
	"adv/pkg/proxypool"
)

func request(router http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestProxyLifecycle(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{})
	router := NewRouter(service.NewProxyService(pool), "secret")
	for range 2 {
		w := request(router, "POST", "/api/v1/proxies", `{"url":"http://alice:password@localhost:8080"}`, "secret")
		if w.Code != http.StatusOK {
			t.Fatalf("add: %d %s", w.Code, w.Body.String())
		}
	}
	w := request(router, "GET", "/api/v1/proxies", "", "secret")
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "alice") || strings.Contains(w.Body.String(), "password") {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	var result struct {
		Data []proxypool.Status `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 1 {
		t.Fatal("duplicate proxy was inserted")
	}
	path := "/api/v1/proxies/" + strconv.FormatUint(result.Data[0].ID, 10)
	if w := request(router, "DELETE", path, "", "secret"); w.Code != http.StatusOK {
		t.Fatalf("delete: %d", w.Code)
	}
	if w := request(router, "DELETE", path, "", "secret"); w.Code != http.StatusNotFound {
		t.Fatalf("repeat delete: %d", w.Code)
	}
	if pool.Len() != 0 {
		t.Fatal("proxy not removed from shared pool")
	}
}

func TestAuthenticationAndValidation(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{})
	svc := service.NewProxyService(pool)
	router := NewRouter(svc, "secret")
	for _, token := range []string{"", "wrong"} {
		w := request(router, "POST", "/api/v1/proxies", `{"url":"http://a:80"}`, token)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("unauthorized: %d", w.Code)
		}
	}
	if pool.Len() != 0 {
		t.Fatal("unauthorized request mutated pool")
	}
	if w := request(NewRouter(svc, ""), "GET", "/api/v1/proxies", "", "anything"); w.Code != http.StatusServiceUnavailable {
		t.Fatal("management enabled without token")
	}
	if w := request(router, "GET", "/healthz", "", ""); w.Code != http.StatusOK {
		t.Fatal("health requires authentication")
	}
	for _, body := range []string{`{`, `null`, `{}`, `{"url":"ftp://a"}`, `{"url":"http://a","extra":1}`, `{"url":"http://a"} {}`, `{"url":"` + strings.Repeat("a", 17000) + `"}`} {
		if w := request(router, "POST", "/api/v1/proxies", body, "secret"); w.Code != http.StatusBadRequest {
			t.Fatalf("invalid body accepted: %d", w.Code)
		}
	}
	if pool.Len() != 0 {
		t.Fatal("invalid request mutated pool")
	}
}
