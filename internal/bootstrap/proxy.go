package bootstrap

import (
	"fmt"

	"adv/internal/config"
	"adv/internal/global"
	"adv/internal/outbound"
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
	global.ProxyPool = pool
	s.onClose("关闭代理池异常", func() error {
		global.ProxyPool = nil
		return nil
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
