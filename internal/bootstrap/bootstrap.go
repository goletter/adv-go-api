// Package bootstrap 初始化共享服务，组装路由并管理资源生命周期。
package bootstrap

import (
	"errors"
	"log/slog"
	"sync"

	"adv/internal/config"
	"adv/internal/recovery"
)

// 同一进程中只有一组 global 实例。
var (
	lifecycle sync.Mutex
	active    *Services
)

type Services struct {
	cleanups []cleanup
}

type cleanup struct {
	message string
	close   func() error
}

// Setup 按依赖顺序初始化。每项成功后立即登记关闭动作。
func (s *Services) Setup(cfg config.Config) error {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	if active != nil {
		return errors.New("已有服务正在使用全局实例")
	}
	active = s

	if err := s.setupLogger(cfg.Log, cfg.Env); err != nil {
		return err
	}
	if err := s.setupDatabase(cfg.MySQL); err != nil {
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
		err = errors.Join(err, recovery.Run(slog.Default(), c.message, c.close))
	}
	s.cleanups = nil
	active = nil
	return err
}
