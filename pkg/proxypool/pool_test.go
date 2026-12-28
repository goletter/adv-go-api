package proxypool

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestRotationAndRemoval(t *testing.T) {
	p, err := New(Config{Proxies: []string{"http://a:80", "http://b:80", "http://c:80", "http://a:80/"}})
	if err != nil || p.Len() != 3 {
		t.Fatalf("New: %v, pool %v", err, p)
	}
	u, _ := p.Next()
	u.Host = "changed"
	if !p.Remove("http://a:80") {
		t.Fatal("remove failed")
	}
	for _, want := range []string{"http://b:80", "http://c:80", "http://b:80"} {
		u, err := p.Next()
		if err != nil || u.String() != want {
			t.Fatalf("Next = %v, %v; want %s", u, err, want)
		}
	}
	p.Remove("http://b:80")
	p.Remove("http://c:80")
	if _, err := p.Next(); !errors.Is(err, ErrNoProxy) {
		t.Fatalf("empty: %v", err)
	}
}

func TestHealth(t *testing.T) {
	const address = "http://a:80"
	p, _ := New(Config{Proxies: []string{address}, FailureThreshold: 2, Cooldown: time.Hour})
	p.ReportFailure(address)
	if _, err := p.Next(); err != nil {
		t.Fatal(err)
	}
	p.ReportSuccess(address)
	p.ReportFailure(address)
	if _, err := p.Next(); err != nil {
		t.Fatal("success did not reset failures")
	}
	p.ReportFailure(address)
	if _, err := p.Next(); !errors.Is(err, ErrNoProxy) {
		t.Fatalf("cooldown: %v", err)
	}
	until := p.entries[0].until
	p.ReportFailure(address)
	if !p.entries[0].until.Equal(until) {
		t.Fatal("cooldown extended")
	}
	p.entries[0].until = time.Now().Add(-time.Second)
	if _, err := p.Next(); err != nil {
		t.Fatalf("recovery: %v", err)
	}
	p.ReportFailure(address)
	if _, err := p.Next(); err != nil {
		t.Fatal("recovery did not reset failures")
	}
	p.ReportFailure(address)
	p.ReportSuccess(address)
	if _, err := p.Next(); err != nil {
		t.Fatal("success did not clear cooldown")
	}
}

func TestValidationAndZeroValue(t *testing.T) {
	var p Pool
	for _, address := range []string{"", "localhost:80", "ftp://a:80", "http://", "http://a:0", "http://a:65536", "http://a:", "http://a/path", "http://a?q=1", "http://a#x"} {
		if err := p.Add(address); !errors.Is(err, ErrInvalidProxy) {
			t.Errorf("Add(%q) = %v", address, err)
		}
	}
	for _, address := range []string{"http://user:pass@a:80", "https://a", "socks5://a:1080", "socks5h://[::1]:1080"} {
		if err := p.Add(address); err != nil {
			t.Errorf("Add(%q) = %v", address, err)
		}
	}
	u, _ := p.Next()
	u.Host = "changed"
	for range 3 {
		p.Next()
	}
	u, _ = p.Next()
	if u.Host != "a:80" {
		t.Fatal("returned URL mutated pool")
	}
	for _, cfg := range []Config{{FailureThreshold: -1}, {Cooldown: -1}, {Proxies: []string{"invalid"}}} {
		if _, err := New(cfg); err == nil {
			t.Fatal("invalid config accepted")
		}
	}
}

func TestSkipsCoolingProxy(t *testing.T) {
	p, _ := New(Config{Proxies: []string{"http://a:80", "http://b:80"}})
	for range 3 {
		p.ReportFailure("http://a:80")
	}
	for range 4 {
		u, err := p.Next()
		if err != nil || u.String() != "http://b:80" {
			t.Fatalf("Next = %v, %v; expected healthy proxy", u, err)
		}
	}
	if p.Len() != 2 {
		t.Fatal("cooling proxy should remain in pool")
	}
}

func TestConcurrentUse(t *testing.T) {
	var p Pool
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 100 {
				p.Add("http://a:80")
				p.Next()
				p.ReportFailure("http://a:80")
				p.ReportSuccess("http://a:80")
				p.Len()
				p.Remove("http://a:80")
			}
		})
	}
	wg.Wait()
}

func TestHTTPTransport(t *testing.T) {
	const proxyURL = "http://proxy.invalid:8080"
	p, _ := New(Config{Proxies: []string{proxyURL}})
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = p.Proxy
	var server sync.WaitGroup
	defer server.Wait()
	transport.DialContext = func(_ context.Context, network, address string) (net.Conn, error) {
		if address != "proxy.invalid:8080" {
			t.Errorf("unexpected dial address: %s", address)
		}
		clientConn, serverConn := net.Pipe()
		server.Go(func() {
			defer serverConn.Close()
			serverConn.SetDeadline(time.Now().Add(5 * time.Second))
			r, err := http.ReadRequest(bufio.NewReader(serverConn))
			if err != nil {
				t.Errorf("read proxy request: %v", err)
				return
			}
			defer r.Body.Close()
			if r.URL.String() != "http://target.invalid/resource" {
				t.Errorf("unexpected target: %s", r.URL)
			}
			if _, err := io.WriteString(serverConn, "HTTP/1.1 200 OK\r\nContent-Length: 7\r\nConnection: close\r\n\r\nproxied"); err != nil {
				t.Errorf("write proxy response: %v", err)
			}
		})
		return clientConn, nil
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: time.Second * 5}
	resp, err := client.Get("http://target.invalid/resource")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != "proxied" {
		t.Fatalf("response: %q, %v", body, err)
	}
	p.Remove(proxyURL)
	if _, err := client.Get("http://target.invalid/resource"); !errors.Is(err, ErrNoProxy) {
		t.Fatalf("empty pool should fail closed: %v", err)
	}
}
