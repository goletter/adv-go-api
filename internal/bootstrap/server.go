package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"adv/internal/config"
	"adv/internal/logging"
)

// RunHTTP 成功绑定监听端口后才启动定时任务，退出时等待正在处理的请求完成。
func (s *Services) RunHTTP(ctx context.Context, cfg config.Config, routes http.Handler) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tasks, err := cfg.Scheduler.Tasks(cfg.RabbitMQ.Enabled)
	if err != nil {
		return err
	}
	server := newHTTPServer(cfg.Server, routes)
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("启动 HTTP 服务失败: %w", err)
	}
	s.startScheduler(ctx, tasks, cfg.Env, cfg.Server.ShutdownTimeout)
	return serveHTTP(ctx, server, listener, cfg.Server.ShutdownTimeout)
}

func newHTTPServer(cfg config.ServerConfig, routes http.Handler) *http.Server {
	return &http.Server{
		Addr:              cfg.Address,
		Handler:           routes,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    cfg.MaxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelError),
	}
}

func serveHTTP(ctx context.Context, server *http.Server, listener net.Listener, shutdownTimeout time.Duration) error {
	logger := slog.Default()
	// 优雅关闭期间保留请求上下文，等请求结束或关闭超时后再取消。
	requests, cancel := context.WithCancel(context.Background())
	defer cancel()
	server.BaseContext = func(net.Listener) context.Context { return requests }
	done := make(chan error, 1)
	go func() {
		// recover 只作用于当前 goroutine，异常时也要通知主流程退出。
		done <- logging.RunWithRecovery(logger, "HTTP 服务监听异常", func() error {
			return server.Serve(listener)
		})
	}()
	logger.Info("HTTP server started", "address", listener.Addr().String())
	select {
	case err := <-done:
		_ = server.Close()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("HTTP server stopping")
		shutdownCtx, stop := context.WithTimeout(context.Background(), shutdownTimeout)
		defer stop()
		shutdownErr := server.Shutdown(shutdownCtx)
		if shutdownErr != nil {
			cancel()
			_ = server.Close()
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
