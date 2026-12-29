package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"adv/internal/config"
	"adv/internal/database"
	"adv/internal/global"
	"adv/internal/logging"
	"adv/internal/outbound"
	"adv/internal/tracing"
	"adv/pkg/proxypool"
)

func (s *Services) setupLogger(cfg logging.Config, env string) error {
	logs, err := logging.New(cfg, os.Stderr)
	if err != nil {
		return fmt.Errorf("初始化日志失败: %w", err)
	}
	previous := slog.Default()
	global.Logger = logs.With("env", env)
	slog.SetDefault(global.Logger)
	s.onClose("关闭日志异常", func() error {
		global.Logger = previous
		slog.SetDefault(previous)
		return logs.Close()
	})
	return nil
}

func (s *Services) setupDatabase(cfg config.MySQLConfig) error {
	db, closeDB, err := database.OpenMySQL(cfg)
	if err != nil {
		return err
	}
	global.DB = db
	s.onClose("关闭数据库异常", func() error {
		global.DB = nil
		return closeDB()
	})
	return nil
}

func (s *Services) setupProxyPool(cfg config.ProxyConfig) error {
	pool, err := proxypool.New(proxypool.Config{
		Proxies:          cfg.URLs,
		FailureThreshold: cfg.FailureThreshold,
		Cooldown:         cfg.Cooldown,
	})
	if err != nil {
		return fmt.Errorf("初始化代理池失败: %w", err)
	}
	global.ProxyPool = pool
	s.onClose("关闭代理池异常", func() error {
		global.ProxyPool = nil
		return nil
	})
	return nil
}

func (s *Services) setupTracing(cfg config.TraceConfig, env string, timeout time.Duration) error {
	tracer, shutdown, err := tracing.New(cfg, env)
	if err != nil {
		return err
	}
	global.Tracer = tracer
	s.onClose("关闭链路追踪异常", func() error {
		global.Tracer = nil
		// 退出信号已取消服务上下文，单独给追踪数据留出刷新时间。
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return shutdown(ctx)
	})
	return nil
}

func (s *Services) setupHTTPClient(cfg config.OutboundConfig) {
	client, closeIdle := outbound.New(global.ProxyPool, cfg.RequestTimeout, global.Tracer)
	global.HTTPClient = client
	s.onClose("关闭 HTTP 客户端异常", func() error {
		global.HTTPClient = nil
		closeIdle()
		return nil
	})
}
