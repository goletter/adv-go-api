package outbound

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"adv/pkg/proxypool"
)

func TestRotationAndHealth(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{Proxies: []string{"http://a:80", "http://b:80"}, FailureThreshold: 1})
	client, closeClient := New(pool, time.Second, nil)
	defer closeClient()
	tr := client.Transport.(*transport)
	var wg sync.WaitGroup
	defer wg.Wait()
	tr.base.DialContext = func(_ context.Context, _, address string) (net.Conn, error) {
		clientConn, serverConn := net.Pipe()
		wg.Go(func() {
			defer serverConn.Close()
			_ = serverConn.SetDeadline(time.Now().Add(3 * time.Second))
			req, err := http.ReadRequest(bufio.NewReader(serverConn))
			if err != nil {
				t.Error(err)
				return
			}
			defer req.Body.Close()
			if req.URL.String() != "http://target.invalid/data" {
				t.Errorf("unexpected target: %s", req.URL)
			}
			status := "200 OK"
			if address == "a:80" {
				status = "407 Proxy Authentication Required"
			}
			_, err = fmt.Fprintf(serverConn, "HTTP/1.1 %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", status, len(address), address)
			if err != nil {
				t.Error(err)
			}
		})
		return clientConn, nil
	}
	for _, want := range []string{"a:80", "b:80", "b:80"} {
		resp, err := client.Get("http://target.invalid/data")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(body) != want {
			t.Fatalf("response %q %v, want %s", body, err, want)
		}
	}
	if pool.List()[0].Available {
		t.Fatal("407 did not cool proxy down")
	}
}

func TestEmptyPoolAndCanceledRequest(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{})
	client, closeClient := New(pool, time.Second, nil)
	defer closeClient()
	if _, err := client.Get("http://target.invalid"); !errors.Is(err, proxypool.ErrNoProxy) {
		t.Fatalf("empty pool: %v", err)
	}
	pool.Add("http://a:80")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://target.invalid", nil)
	if _, err := client.Do(req); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request: %v", err)
	}
	if pool.List()[0].Failures != 0 {
		t.Fatal("cancellation counted as proxy failure")
	}
}

func TestProxyDialErrorAffectsHealth(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{Proxies: []string{"http://a:80"}, FailureThreshold: 1})
	client, closeClient := New(pool, time.Second, nil)
	defer closeClient()
	client.Transport.(*transport).base.DialContext = func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Err: errors.New("unavailable")}
	}
	_, err := client.Get("http://target.invalid")
	if err == nil {
		t.Fatal("expected connection failure")
	}
	if pool.List()[0].Available {
		t.Fatal("proxy connection failure not reported")
	}
}

func TestRoundTripClosesBodyWhenPoolEmpty(t *testing.T) {
	pool, _ := proxypool.New(proxypool.Config{})
	client, closeClient := New(pool, time.Second, nil)
	defer closeClient()
	body := &trackedBody{Reader: strings.NewReader("payload")}
	req, _ := http.NewRequest("POST", "http://target.invalid", body)
	_, _ = client.Transport.RoundTrip(req)
	if !body.closed {
		t.Fatal("request body was not closed")
	}
}

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error { b.closed = true; return nil }
