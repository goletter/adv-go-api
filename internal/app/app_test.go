package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"adv/internal/config"
)

// memoryListener exercises the real HTTP server lifecycle without binding a port.
type memoryListener struct {
	conn     net.Conn
	accepted bool
	closed   chan struct{}
	once     sync.Once
}

func (l *memoryListener) Accept() (net.Conn, error) {
	if !l.accepted {
		l.accepted = true
		return l.conn, nil
	}
	<-l.closed
	return nil, net.ErrClosed
}
func (l *memoryListener) Close() error   { l.once.Do(func() { close(l.closed) }); return nil }
func (l *memoryListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080} }

func TestShutdown(t *testing.T) {
	for _, force := range []bool{false, true} {
		name := "graceful"
		if force {
			name = "deadline"
		}
		t.Run(name, func(t *testing.T) {
			cfg, err := config.Load(nil, func(string) string { return "" }, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			cfg.ShutdownTimeout = time.Second
			if force {
				cfg.ShutdownTimeout = 20 * time.Millisecond
			}
			a, err := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil {
				t.Fatal(err)
			}
			defer a.closeOutbound()
			started, release := make(chan struct{}), make(chan struct{})
			finished := make(chan error, 1)
			a.server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				select {
				case <-release:
					finished <- r.Context().Err()
					_, _ = io.WriteString(w, "completed")
				case <-r.Context().Done():
					finished <- r.Context().Err()
				}
			})
			clientConn, serverConn := net.Pipe()
			defer clientConn.Close()
			defer serverConn.Close()
			listener := &memoryListener{conn: serverConn, closed: make(chan struct{})}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			serverDone := make(chan error, 1)
			go func() { serverDone <- a.serve(ctx, listener) }()
			tr := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return clientConn, nil }}
			defer tr.CloseIdleConnections()
			client := &http.Client{Transport: tr, Timeout: 3 * time.Second}
			responseDone := make(chan error, 1)
			go func() {
				resp, err := client.Get("http://memory/slow")
				if err == nil {
					_, err = io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
				responseDone <- err
			}()
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("request did not start")
			}
			cancel()
			select {
			case <-listener.closed:
			case <-time.After(3 * time.Second):
				t.Fatal("listener not closed")
			}
			if !force {
				close(release)
			}
			select {
			case err := <-serverDone:
				if force && !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("shutdown: %v", err)
				}
				if !force && err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("shutdown did not finish")
			}
			select {
			case err := <-finished:
				if force && !errors.Is(err, context.Canceled) {
					t.Fatalf("request not canceled: %v", err)
				}
				if !force && err != nil {
					t.Fatalf("graceful request canceled early: %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("handler did not finish")
			}
			if err := <-responseDone; !force && err != nil {
				t.Fatalf("response: %v", err)
			}
		})
	}
}
