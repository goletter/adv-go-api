package bootstrap

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strconv"

	"github.com/redis/go-redis/v9"

	"adv/internal/config"
	"adv/pkg/cache"
)

func (s *Services) setupRedis(cfg config.RedisConfig, env string) error {
	if !cfg.Enabled {
		return nil
	}

	opts := &redis.Options{
		Addr:                  net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Username:              cfg.Username,
		Password:              cfg.Password,
		DB:                    cfg.DB,
		DialTimeout:           cfg.ConnectTimeout,
		ContextTimeoutEnabled: true,
	}
	if cfg.TLS {
		opts.TLSConfig = &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}
	}
	client := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), cfg.ConnectTimeout)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return fmt.Errorf("连接 Redis 失败: %w", err)
	}
	s.redis = client
	s.cache = cache.New(client, "adv:"+env+":cache:")
	s.onClose("关闭 Redis 异常", client.Close)
	return nil
}
