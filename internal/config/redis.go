package config

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

type RedisConfig struct {
	Enabled        bool
	Host           string
	Port           int
	Username       string
	Password       string
	DB             int
	TLS            bool
	ConnectTimeout time.Duration
}

func defaultRedis() RedisConfig {
	return RedisConfig{Host: "127.0.0.1", Port: 6379, ConnectTimeout: 5 * time.Second}
}

func (c *RedisConfig) applyEnv(getenv func(string) string) error {
	overrideEnv(&c.Host, getenv("ADV_REDIS_HOST"))
	overrideEnv(&c.Username, getenv("ADV_REDIS_USERNAME"))
	overrideEnv(&c.Password, getenv("ADV_REDIS_PASSWORD"))
	if value := getenv("ADV_REDIS_ENABLED"); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return errors.New("ADV_REDIS_ENABLED 必须是布尔值")
		}
		c.Enabled = enabled
	}
	if value := getenv("ADV_REDIS_PORT"); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil {
			return errors.New("ADV_REDIS_PORT 必须是整数")
		}
		c.Port = port
	}
	if value := getenv("ADV_REDIS_DB"); value != "" {
		db, err := strconv.Atoi(value)
		if err != nil {
			return errors.New("ADV_REDIS_DB 必须是整数")
		}
		c.DB = db
	}
	return nil
}

func (c RedisConfig) Validate() error {
	if !c.Enabled {
		return nil
	}
	if strings.TrimSpace(c.Host) == "" || strings.ContainsAny(c.Host, " \t\r\n/@") {
		return errors.New("redis.host 必须是主机名或 IP 地址")
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("redis.port 必须在 1 到 65535 之间")
	}
	if c.DB < 0 {
		return errors.New("redis.db 不能为负数")
	}
	if c.ConnectTimeout <= 0 {
		return errors.New("redis.connect_timeout 必须大于零")
	}
	return nil
}
