package bootstrap

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"adv/internal/config"
)

func (s *Services) setupTracing(cfg config.TraceConfig, env string, timeout time.Duration) error {
	if !cfg.Enabled {
		return nil
	}
	opts := []sdktrace.TracerProviderOption{
		sdktrace.WithResource(resource.NewSchemaless(
			attribute.String("service.name", cfg.ServiceName),
			attribute.String("deployment.environment.name", env),
		)),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(cfg.SampleRatio))),
	}
	// 未配置采集器时仍生成追踪 ID 并传递采样决策。
	if cfg.Endpoint != "" {
		exporter, err := otlptracehttp.New(context.Background(), otlptracehttp.WithEndpointURL(cfg.Endpoint))
		if err != nil {
			return fmt.Errorf("初始化链路追踪导出器失败: %w", err)
		}
		opts = append(opts, sdktrace.WithBatcher(exporter))
	}
	provider := sdktrace.NewTracerProvider(opts...)
	s.tracer = provider.Tracer("adv")
	s.onClose("关闭链路追踪异常", func() error {
		// 退出信号已取消服务上下文，单独给追踪数据留出刷新时间。
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return provider.Shutdown(ctx)
	})
	return nil
}
