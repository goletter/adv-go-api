package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"adv/internal/app"
	"adv/internal/config"
	"adv/internal/logging"
)

func main() {
	os.Exit(run())
}

func run() (code int) {
	cfg, err := config.Load(os.Args[1:], os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		slog.Error("加载配置失败", "error", err)
		return 1
	}
	logs, err := logging.New(cfg.Log, os.Stderr)
	if err != nil {
		slog.Error("初始化日志服务失败", "error", err)
		return 1
	}
	logger := logs.With("env", cfg.Env)
	slog.SetDefault(logger)
	defer func() {
		if err := logs.Close(); err != nil {
			slog.Error("关闭日志文件失败", "error", err)
			code = 1
		}
	}()

	server, err := app.New(cfg, logger)
	if err != nil {
		slog.Error("初始化服务失败", "error", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx); err != nil {
		slog.Error("HTTP 服务运行失败", "error", err)
		return 1
	}
	return 0
}
