// Package server 负责 HTTP 服务的监听和优雅关闭。
package server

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

// Server 管理一次 HTTP 服务运行周期。
type Server struct {
	httpServer      *http.Server
	logger          *slog.Logger
	shutdownTimeout time.Duration
}

func New(cfg config.ServerConfig, logger *slog.Logger, routes http.Handler) *Server {
	return &Server{
		httpServer: &http.Server{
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

func (s *Server) Run(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", s.httpServer.Addr)
	if err != nil {
		return fmt.Errorf("启动 HTTP 服务失败: %w", err)
	}
	return s.serve(ctx, listener)
}

func (s *Server) serve(ctx context.Context, listener net.Listener) error {
	// 优雅关闭期间保留请求上下文，等请求结束或关闭超时后再取消。
	requests, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.httpServer.BaseContext = func(net.Listener) context.Context { return requests }
	done := make(chan error, 1)
	go func() {
		// recover 只作用于当前 goroutine，异常时也要通知主流程退出。
		done <- recovery.Run(s.logger, "HTTP 服务监听异常", func() error {
			return s.httpServer.Serve(listener)
		})
	}()
	s.logger.Info("HTTP server started", "address", listener.Addr().String())
	select {
	case err := <-done:
		_ = s.httpServer.Close()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		s.logger.Info("HTTP server stopping")
		shutdownCtx, stop := context.WithTimeout(context.Background(), s.shutdownTimeout)
		defer stop()
		shutdownErr := s.httpServer.Shutdown(shutdownCtx)
		if shutdownErr != nil {
			cancel()
			_ = s.httpServer.Close()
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
