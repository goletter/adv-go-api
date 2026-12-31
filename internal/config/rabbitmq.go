package config

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"time"
)

type RabbitMQConfig struct {
	Enabled        bool
	Host           string
	Port           int
	Username       string
	Password       string
	VHost          string
	TLS            bool
	ConnectTimeout time.Duration
}

func defaultRabbitMQ() RabbitMQConfig {
	return RabbitMQConfig{Host: "127.0.0.1", Port: 5672, Username: "adv", VHost: "/", ConnectTimeout: 5 * time.Second}
}

func (c *RabbitMQConfig) applyEnv(getenv func(string) string) error {
	overrideEnv(&c.Host, getenv("ADV_RABBITMQ_HOST"))
	overrideEnv(&c.Username, getenv("ADV_RABBITMQ_USERNAME"))
	overrideEnv(&c.Password, getenv("ADV_RABBITMQ_PASSWORD"))
	overrideEnv(&c.VHost, getenv("ADV_RABBITMQ_VHOST"))
	if v := getenv("ADV_RABBITMQ_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return errors.New("ADV_RABBITMQ_ENABLED 必须是布尔值")
		}
		c.Enabled = b
	}
	if v := getenv("ADV_RABBITMQ_TLS"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return errors.New("ADV_RABBITMQ_TLS 必须是布尔值")
		}
		c.TLS = b
	}
	if v := getenv("ADV_RABBITMQ_PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil {
			return errors.New("ADV_RABBITMQ_PORT 必须是整数")
		}
		c.Port = port
	}
	if v := getenv("ADV_RABBITMQ_CONNECT_TIMEOUT"); v != "" {
		timeout, err := time.ParseDuration(v)
		if err != nil {
			return errors.New("ADV_RABBITMQ_CONNECT_TIMEOUT 必须是有效时长")
		}
		c.ConnectTimeout = timeout
	}
	return nil
}

func (c RabbitMQConfig) Validate() error {
	if !c.Enabled {
		return nil
	}
	if c.Host == "" || strings.ContainsAny(c.Host, " \t\r\n/@?#%[]") || (strings.Contains(c.Host, ":") && net.ParseIP(c.Host) == nil) {
		return errors.New("rabbitmq.host 必须是主机名或 IP 地址")
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("rabbitmq.port 必须在 1 到 65535 之间")
	}
	if strings.TrimSpace(c.Username) == "" || c.Password == "" || c.VHost == "" {
		return errors.New("启用 RabbitMQ 时 username、password 和 vhost 不能为空")
	}
	if len(c.VHost) > 255 {
		return errors.New("rabbitmq.vhost 不能超过 255 字节")
	}
	if c.ConnectTimeout <= 0 {
		return errors.New("rabbitmq.connect_timeout 必须大于零")
	}
	return nil
}
