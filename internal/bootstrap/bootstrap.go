// Package bootstrap 初始化共享服务，组装路由并管理资源生命周期。
package bootstrap

import (
	"errors"
	"log/slog"
	"net/http"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"

	"adv/internal/config"
	"adv/internal/logging"
	"adv/pkg/cache"
	"adv/pkg/proxypool"
	"adv/pkg/queue"
)

// Setup 会替换进程默认日志，同一时间只允许一组服务运行。
var (
	lifecycle sync.Mutex
	active    *Services
)

// Services 持有启动时创建的共享资源，零值可直接调用 Setup。
type Services struct {
	db         *gorm.DB         // 未启用 MySQL 时为 nil
	redis      *redis.Client    // 未启用 Redis 时为 nil
	rabbitMQ   *amqp.Connection // 每个发布者或消费者独立创建通道
	queue      queue.Client
	cache      cache.Cache
	proxyPool  *proxypool.Pool
	httpClient *http.Client // 通过共享代理池发送请求
	tracer     trace.Tracer // 未启用链路追踪时为 nil
	cleanups   []cleanup
}

type cleanup struct {
	message string
	close   func() error
}

// Setup 按依赖顺序初始化，需释放的资源在创建后立即登记关闭动作。
func (s *Services) Setup(cfg config.Config) error {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if active != nil {
		return errors.New("已有服务正在运行")
	}
	active = s

	if err := s.setupLogger(cfg.Log, cfg.Env); err != nil {
		return err
	}
	if err := s.setupDatabase(cfg.MySQL); err != nil {
		return err
	}
	if err := s.setupRedis(cfg.Redis, cfg.Env); err != nil {
		return err
	}
	if err := s.setupRabbitMQ(cfg.RabbitMQ); err != nil {
		return err
	}
	if err := s.setupProxyPool(cfg.Proxy); err != nil {
		return err
	}
	if err := s.setupTracing(cfg.Trace, cfg.Env, cfg.Server.ShutdownTimeout); err != nil {
		return err
	}
	s.setupHTTPClient(cfg.Outbound)
	return nil
}

func (s *Services) onClose(message string, closeFn func() error) {
	s.cleanups = append(s.cleanups, cleanup{message: message, close: closeFn})
}

// Close 按初始化的逆序清理，单个组件关闭失败不影响后续组件。
func (s *Services) Close() error {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if active != s {
		return nil
	}
	var err error
	for i := len(s.cleanups) - 1; i >= 0; i-- {
		c := s.cleanups[i]
		err = errors.Join(err, logging.RunWithRecovery(slog.Default(), c.message, c.close))
	}
	*s = Services{}
	active = nil
	return err
}
