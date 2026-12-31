package config

import (
	"fmt"
	"strings"
)

func validateEnvironment(env string) error {
	switch env {
	case "dev", "test", "prod":
		return nil
	default:
		return fmt.Errorf("运行环境必须是 dev、test 或 prod")
	}
}

func (c Config) Validate() error {
	if err := c.Server.Validate(); err != nil {
		return err
	}
	if c.Proxy.FailureThreshold <= 0 || c.Proxy.Cooldown <= 0 || c.Outbound.RequestTimeout <= 0 {
		return fmt.Errorf("失败阈值和超时配置必须大于零")
	}
	if strings.ContainsAny(c.Auth.AdminToken, " \t\r\n") {
		return fmt.Errorf("管理令牌不能包含空白字符")
	}
	if err := c.MySQL.Validate(); err != nil {
		return err
	}
	if err := c.Redis.Validate(); err != nil {
		return err
	}
	if err := c.RabbitMQ.Validate(); err != nil {
		return err
	}
	if _, err := c.Scheduler.Tasks(c.RabbitMQ.Enabled); err != nil {
		return err
	}
	if err := c.Log.Validate(); err != nil {
		return err
	}
	return c.Trace.Validate()
}
