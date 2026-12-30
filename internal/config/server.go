package config

import (
	"errors"
	"net"
	"strconv"
	"time"
)

// ServerConfig 定义 HTTP 监听、请求超时和优雅关闭参数。
type ServerConfig struct {
	Address           string
	TrustedProxyHops  int
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	MaxHeaderBytes    int
	ShutdownTimeout   time.Duration
}

func defaultServer() ServerConfig {
	return ServerConfig{
		Address:           "127.0.0.1:8080",
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ShutdownTimeout:   10 * time.Second,
	}
}

func (c ServerConfig) Validate() error {
	_, port, err := net.SplitHostPort(c.Address)
	if err != nil {
		return errors.New("监听地址必须采用 host:port 格式")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("监听端口必须在 1 到 65535 之间")
	}
	switch {
	case c.TrustedProxyHops < 0:
		return errors.New("server.trusted_proxy_hops 不能为负数")
	case c.ReadHeaderTimeout <= 0:
		return errors.New("server.read_header_timeout 必须大于零")
	case c.ReadTimeout <= 0:
		return errors.New("server.read_timeout 必须大于零")
	case c.WriteTimeout <= 0:
		return errors.New("server.write_timeout 必须大于零")
	case c.IdleTimeout <= 0:
		return errors.New("server.idle_timeout 必须大于零")
	case c.MaxHeaderBytes <= 0:
		return errors.New("server.max_header_bytes 必须大于零")
	case c.ShutdownTimeout <= 0:
		return errors.New("server.shutdown_timeout 必须大于零")
	}
	return nil
}
