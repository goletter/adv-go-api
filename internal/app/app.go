// Package app 负责 HTTP 服务的监听和优雅关闭。
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"adv/internal/config"
	"adv/internal/recovery"
)

// App 管理一次 HTTP 服务运行周期。
type App struct {
	server          *http.Server
	logger          *slog.Logger
	shutdownTimeout time.Duration
}

func New(cfg config.Config, logger *slog.Logger, routes http.Handler) *App {
	return &App{
		server: &http.Server{
			Addr:              cfg.Address,
			Handler:           routes,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       60 * time.Second,
			MaxHeaderBytes:    1 << 20,
			ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
		},
		logger:          logger,
		shutdownTimeout: cfg.ShutdownTimeout,
	}
}

func (a *App) Run(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", a.server.Addr)
	if err != nil {
		return fmt.Errorf("启动 HTTP 服务失败: %w", err)
	}
	return a.serve(ctx, listener)
}

func (a *App) serve(ctx context.Context, listener net.Listener) error {
	// Request contexts survive the signal during the graceful drain; force
	// cancellation happens when shutdown finishes or its deadline expires.
	requests, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.server.BaseContext = func(net.Listener) context.Context { return requests }
	done := make(chan error, 1)
	go func() {
		// recover 只作用于当前 goroutine，异常时也要通知主流程退出。
		done <- recovery.Run(a.logger, "HTTP 服务监听异常", func() error {
			return a.server.Serve(listener)
		})
	}()
	a.logger.Info("HTTP server started", "address", listener.Addr().String())
	select {
	case err := <-done:
		_ = a.server.Close()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		a.logger.Info("HTTP server stopping")
		shutdownCtx, stop := context.WithTimeout(context.Background(), a.shutdownTimeout)
		defer stop()
		shutdownErr := a.server.Shutdown(shutdownCtx)
		if shutdownErr != nil {
			cancel()
			_ = a.server.Close()
		}
		serveErr := <-done
		if shutdownErr != nil {
			return fmt.Errorf("关闭 HTTP 服务失败: %w", shutdownErr)
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return serveErr
		}
		return nil
	}
}
