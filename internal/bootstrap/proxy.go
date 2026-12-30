package bootstrap

import (
	"fmt"

	"adv/internal/config"
	"adv/pkg/proxypool"
)

func (s *Services) setupProxyPool(cfg config.ProxyConfig) error {
	pool, err := proxypool.New(proxypool.Config{
		Proxies:          cfg.URLs,
		FailureThreshold: cfg.FailureThreshold,
		Cooldown:         cfg.Cooldown,
	})
	if err != nil {
		return fmt.Errorf("初始化代理池失败: %w", err)
	}
	s.proxyPool = pool
	return nil
}
