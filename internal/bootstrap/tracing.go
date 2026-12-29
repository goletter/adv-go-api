package bootstrap

import (
	"context"
	"time"

	"adv/internal/config"
	"adv/internal/global"
	"adv/internal/tracing"
)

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
