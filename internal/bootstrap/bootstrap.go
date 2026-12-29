// Package bootstrap 负责组装服务依赖和管理资源。
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"adv/internal/app"
	"adv/internal/config"
	"adv/internal/database"
	"adv/internal/global"
	"adv/internal/handler"
	"adv/internal/logging"
	"adv/internal/outbound"
	"adv/internal/recovery"
	"adv/internal/router"
	"adv/internal/service"
	"adv/internal/tracing"
	"adv/pkg/proxypool"
)

// 同一进程内一次只允许一个 Server 管理共享实例。
var (
	serverMu     sync.Mutex
	activeServer *Server
)

type Server struct {
	cfg config.Config

	closeLogger   func() error
	closeDatabase func() error
	closeTracing  func(context.Context) error
	closeClient   func()
}

// LoadConfig 创建服务。调用方应立即 defer server.Close()，包括启动失败的情况。
func LoadConfig(args []string) (*Server, error) {
	cfg, err := config.Load(args, os.Getenv, os.Stderr)
	if err != nil {
		return nil, err
	}
	serverMu.Lock()
	defer serverMu.Unlock()
	if activeServer != nil {
		return nil, errors.New("已有服务正在使用全局实例")
	}
	activeServer = &Server{cfg: cfg}
	return activeServer, nil
}

func (s *Server) SetupLogger() error {
	logs, err := logging.New(s.cfg.Log, os.Stderr)
	if err != nil {
		return fmt.Errorf("初始化日志失败: %w", err)
	}
	previous := slog.Default()
	global.Logger = logs.With("env", s.cfg.Env)
	slog.SetDefault(global.Logger)
	s.closeLogger = func() error {
		global.Logger = previous
		slog.SetDefault(previous)
		return logs.Close()
	}
	return nil
}

func (s *Server) SetupDatabase() error {
	db, closeDB, err := database.OpenMySQL(s.cfg.MySQL)
	if err != nil {
		return err
	}
	global.DB, s.closeDatabase = db, closeDB
	return nil
}

func (s *Server) SetupProxyPool() error {
	pool, err := proxypool.New(proxypool.Config{
		Proxies:          s.cfg.Proxies,
		FailureThreshold: s.cfg.FailureThreshold,
		Cooldown:         s.cfg.Cooldown,
	})
	if err != nil {
		return fmt.Errorf("初始化代理池失败: %w", err)
	}
	global.ProxyPool = pool
	return nil
}

func (s *Server) SetupTracing() error {
	tracer, shutdown, err := tracing.New(s.cfg.Trace, s.cfg.Env)
	if err != nil {
		return err
	}
	global.Tracer, s.closeTracing = tracer, shutdown
	return nil
}

func (s *Server) SetupHTTPClient() {
	global.HTTPClient, s.closeClient = outbound.New(global.ProxyPool, s.cfg.RequestTimeout, global.Tracer)
}

func (s *Server) SetupRouter() http.Handler {
	handlers := router.Handlers{
		Proxies:         handler.NewProxy(service.NewProxyService(global.ProxyPool)),
		AccountInsights: handler.NewAccountInsight(service.NewAccountInsightService(global.DB)),
	}
	return router.New(global.Logger, global.Tracer, s.cfg.AdminToken, handlers)
}

func (s *Server) ListenAndServe(ctx context.Context, routes http.Handler) error {
	return app.New(s.cfg, global.Logger, routes).Run(ctx)
}

// Close 也用于启动中途失败的情况，只释放已经初始化的资源。
func (s *Server) Close() error {
	serverMu.Lock()
	defer serverMu.Unlock()
	if activeServer != s {
		return nil
	}
	activeServer = nil

	var err error
	// 各资源独立释放，某一步发生 panic 时仍继续关闭后续资源。
	closeResource := func(message string, closeFn func() error) {
		err = errors.Join(err, recovery.Run(slog.Default(), message, closeFn))
	}
	if s.closeClient != nil {
		closeResource("关闭 HTTP 客户端异常", func() error {
			s.closeClient()
			return nil
		})
		global.HTTPClient = nil
	}
	if s.closeTracing != nil {
		// 退出信号已取消服务上下文，使用独立的超时刷新追踪数据。
		ctx, cancel := context.WithTimeout(context.Background(), s.cfg.ShutdownTimeout)
		closeResource("关闭链路追踪异常", func() error { return s.closeTracing(ctx) })
		cancel()
		global.Tracer = nil
	}
	global.ProxyPool = nil
	if s.closeDatabase != nil {
		closeResource("关闭数据库异常", s.closeDatabase)
		global.DB = nil
	}
	if s.closeLogger != nil {
		closeResource("关闭日志异常", s.closeLogger)
	}
	return err
}
