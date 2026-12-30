package bootstrap

import (
	"fmt"
	"log/slog"
	"os"

	"adv/internal/logging"
)

func (s *Services) setupLogger(cfg logging.Config, env string) error {
	logs, err := logging.New(cfg, os.Stderr)
	if err != nil {
		return fmt.Errorf("初始化日志失败: %w", err)
	}
	previous := slog.Default()
	slog.SetDefault(logs.With("env", env))
	s.onClose("关闭日志异常", func() error {
		slog.SetDefault(previous)
		return logs.Close()
	})
	return nil
}
