package config

import (
	"fmt"
	"net"
	"strconv"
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
	_, port, err := net.SplitHostPort(c.Server.Address)
	if err != nil {
		return fmt.Errorf("监听地址必须采用 host:port 格式")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("监听端口必须在 1 到 65535 之间")
	}
	if c.Proxy.FailureThreshold <= 0 || c.Proxy.Cooldown <= 0 || c.Outbound.RequestTimeout <= 0 || c.Server.ShutdownTimeout <= 0 {
		return fmt.Errorf("失败阈值和超时配置必须大于零")
	}
	if strings.ContainsAny(c.Auth.AdminToken, " \t\r\n") {
		return fmt.Errorf("管理令牌不能包含空白字符")
	}
	if err := c.MySQL.Validate(); err != nil {
		return err
	}
	if err := c.Log.Validate(); err != nil {
		return err
	}
	return c.Trace.Validate()
}
