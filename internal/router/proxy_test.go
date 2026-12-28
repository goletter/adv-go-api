package router

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"adv/pkg/proxypool"
)

func TestProxyLifecycle(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{})
	router := testRouter(pool, "secret")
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

func TestProxyVersionsShareState(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{})
	router := testRouter(pool, "secret")
	const v1, v2 = "/api/v1/proxies", "/api/v2/proxies"
	created := request(router, "POST", v2, `{"url":"http://alice:password@localhost:8080"}`, "secret")
	if created.Code != http.StatusOK {
		t.Fatalf("v2 add: %d %s", created.Code, created.Body)
	}
	legacy := request(router, "GET", v1, "", "secret")
	current := request(router, "GET", v2, "", "secret")
	if legacy.Code != http.StatusOK || current.Code != http.StatusOK || legacy.Body.String() != current.Body.String() {
		t.Fatal("v1 and v2 returned different proxy lists")
	}
	if strings.Contains(current.Body.String(), "alice") || strings.Contains(current.Body.String(), "password") {
		t.Fatal("v2 exposed proxy credentials")
	}
	var list struct {
		Data []proxypool.Status `json:"data"`
	}
	if err := json.Unmarshal(legacy.Body.Bytes(), &list); err != nil || len(list.Data) != 1 {
		t.Fatal("v1 could not read the proxy added through v2")
	}
	id := strconv.FormatUint(list.Data[0].ID, 10)
	if w := request(router, "DELETE", v2+"/"+id, "", "secret"); w.Code != http.StatusOK {
		t.Fatalf("v2 delete: %d", w.Code)
	}
	if w := request(router, "DELETE", v1+"/"+id, "", "secret"); w.Code != http.StatusNotFound {
		t.Fatal("v1 still sees the proxy deleted through v2")
	}
}

func TestProxyAuthenticationAndValidation(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{})
	router := testRouter(pool, "secret")
	for _, token := range []string{"", "wrong"} {
		w := request(router, "POST", "/api/v1/proxies", `{"url":"http://a:80"}`, token)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("unauthorized: %d", w.Code)
		}
	}
	if pool.Len() != 0 {
		t.Fatal("unauthorized request mutated pool")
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
