package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"adv/internal/bootstrap"
	"adv/internal/config"
	"adv/internal/logging"
)

// @title adv-api
// @version v1
// @description 账户需求管理、账户报表查询、内存代理管理和公开健康检查。管理接口需提供 Bearer 令牌。
// @servers.url http://127.0.0.1:8080
// @servers.description 本机默认地址
// @tag.name 系统
// @tag.name 账户需求
// @tag.name 账户报表
// @tag.name 代理管理
// @security adminToken
// @securityDefinitions.bearerauth adminToken
// @description 使用服务启动时配置的管理令牌，Bearer Token 输入框只填令牌原值。
func main() {
	// 配置加载前和日志文件关闭后，错误也按 JSON 输出。
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	os.Exit(run(os.Args[1:]))
}

func run(args []string) (exitCode int) {
	var services bootstrap.Services
	defer func() {
		// 在关闭日志前记录异常，启动失败时也要释放已初始化的资源。
		if cause := recover(); cause != nil {
			slog.Error("服务运行异常", logging.PanicDetails(cause))
			exitCode = 1
		}
		if err := services.Close(); err != nil {
			slog.Error("关闭服务资源失败", "error", err)
			exitCode = 1
		}
	}()

	cfg, err := config.Load(args, os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		slog.Error("加载配置失败", "error", err)
		return 1
	}

	if err := services.Setup(cfg); err != nil {
		slog.Error("初始化服务失败", "error", err)
		return 1
	}
	routes := services.SetupRouter(cfg.Auth, cfg.Server.TrustedProxyHops)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := bootstrap.RunHTTP(ctx, cfg.Server, routes); err != nil {
		slog.Error("服务运行失败", "error", err)
		return 1
	}
	return 0
}
