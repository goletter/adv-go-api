// Package app assembles dependencies and owns the service lifecycle.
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
	"adv/internal/handler"
	"adv/internal/outbound"
	"adv/internal/router"
	"adv/internal/service"
	"adv/internal/tracing"
	"adv/pkg/proxypool"
)

// App is assembled once and Run must be called at most once.
type App struct {
	server          *http.Server
	logger          *slog.Logger
	shutdownTimeout time.Duration
	closeOutbound   func()
	closeTracing    func(context.Context) error
	// Client is shared by future business services, injected in New.
	Client *http.Client
}

func New(cfg config.Config, logger *slog.Logger) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	pool, err := proxypool.New(proxypool.Config{Proxies: cfg.Proxies, FailureThreshold: cfg.FailureThreshold, Cooldown: cfg.Cooldown})
	if err != nil {
		return nil, fmt.Errorf("初始化代理池失败: %w", err)
	}
	tracer, closeTracing, err := tracing.New(cfg.Trace, cfg.Env)
	if err != nil {
		return nil, err
	}
	client, closeOutbound := outbound.New(pool, cfg.RequestTimeout, tracer)
	handlers := router.Handlers{
		Proxies: handler.NewProxy(service.NewProxyService(pool)),
	}
	return &App{
		server: &http.Server{
			Addr:              cfg.Address,
			Handler:           router.New(logger, tracer, cfg.AdminToken, handlers),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       60 * time.Second,
			MaxHeaderBytes:    1 << 20,
			ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
		},
		logger:          logger,
		shutdownTimeout: cfg.ShutdownTimeout,
		Client:          client,
		closeOutbound:   closeOutbound,
		closeTracing:    closeTracing,
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	defer a.close()
	if err := ctx.Err(); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", a.server.Addr)
	if err != nil {
		return fmt.Errorf("启动 HTTP 服务失败: %w", err)
	}
	return a.serve(ctx, listener)
}

func (a *App) close() {
	a.closeOutbound()
	// The process signal has already canceled Run's context. Give pending
	// batches a fresh bounded context after HTTP requests have drained.
	ctx, cancel := context.WithTimeout(context.Background(), a.shutdownTimeout)
	defer cancel()
	if err := a.closeTracing(ctx); err != nil {
		a.logger.Error("关闭链路追踪失败", "error", err)
	}
}

func (a *App) serve(ctx context.Context, listener net.Listener) error {
	// Request contexts survive the signal during the graceful drain; force
	// cancellation happens when shutdown finishes or its deadline expires.
	requests, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.server.BaseContext = func(net.Listener) context.Context { return requests }
	done := make(chan error, 1)
	go func() { done <- a.server.Serve(listener) }()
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
