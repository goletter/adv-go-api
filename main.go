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
	"adv/internal/recovery"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) (exitCode int) {
	var boot *bootstrap.Server
	defer func() {
		// 先记录异常，再关闭日志和其他已初始化的资源。
		if cause := recover(); cause != nil {
			slog.Error("服务运行异常", recovery.Details(cause))
			exitCode = 1
		}
		if boot != nil {
			if err := boot.Close(); err != nil {
				slog.Error("关闭服务资源失败", "error", err)
				exitCode = 1
			}
		}
	}()

	// 加载配置
	boot, err := bootstrap.LoadConfig(args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		slog.Error("加载配置失败", "error", err)
		return 1
	}

	if err := startServer(boot); err != nil {
		slog.Error("服务运行失败", "error", err)
		return 1
	}
	return 0
}

func startServer(boot *bootstrap.Server) error {
	// 初始化日志
	if err := boot.SetupLogger(); err != nil {
		return err
	}

	// 初始化数据库
	if err := boot.SetupDatabase(); err != nil {
		return err
	}

	// 初始化代理池和链路追踪
	if err := boot.SetupProxyPool(); err != nil {
		return err
	}
	if err := boot.SetupTracing(); err != nil {
		return err
	}

	// 创建共享 HTTP 客户端并注册路由
	boot.SetupHTTPClient()
	router := boot.SetupRouter()

	// 启动服务，收到退出信号后优雅关闭
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return boot.ListenAndServe(ctx, router)
}
