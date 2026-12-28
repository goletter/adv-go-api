package config

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type fileConfig struct {
	Server struct {
		Address         string `toml:"address"`
		ShutdownTimeout string `toml:"shutdown_timeout"`
	} `toml:"server"`
	Auth struct {
		AdminToken string `toml:"admin_token"`
	} `toml:"auth"`
	Proxy struct {
		URLs             []string `toml:"urls"`
		FailureThreshold int      `toml:"failure_threshold"`
		Cooldown         string   `toml:"cooldown"`
	} `toml:"proxy"`
	Outbound struct {
		RequestTimeout string `toml:"request_timeout"`
	} `toml:"outbound"`
}

func loadFile(path string, cfg *Config) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var values fileConfig
	values.Server.Address = cfg.Address
	values.Server.ShutdownTimeout = cfg.ShutdownTimeout.String()
	values.Auth.AdminToken = cfg.AdminToken
	values.Proxy.URLs = cfg.Proxies
	values.Proxy.FailureThreshold = cfg.FailureThreshold
	values.Proxy.Cooldown = cfg.Cooldown.String()
	values.Outbound.RequestTimeout = cfg.RequestTimeout.String()
	if err := toml.NewDecoder(f).DisallowUnknownFields().Decode(&values); err != nil {
		// TOML errors can contain source text, including credentials. Return only
		// the source position or a generic message, never the original content.
		var decodeErr *toml.DecodeError
		if errors.As(err, &decodeErr) {
			row, column := decodeErr.Position()
			return fmt.Errorf("配置文件 %s 第 %d 行第 %d 列格式或字段类型错误", path, row, column)
		}
		var unknown *toml.StrictMissingError
		if errors.As(err, &unknown) {
			return fmt.Errorf("配置文件 %s 包含未知配置项，请检查字段名称", path)
		}
		return fmt.Errorf("无法解析配置文件 %s", path)
	}
	for _, field := range []struct {
		name   string
		value  string
		target *time.Duration
	}{
		{"server.shutdown_timeout", values.Server.ShutdownTimeout, &cfg.ShutdownTimeout},
		{"proxy.cooldown", values.Proxy.Cooldown, &cfg.Cooldown},
		{"outbound.request_timeout", values.Outbound.RequestTimeout, &cfg.RequestTimeout},
	} {
		duration, err := time.ParseDuration(field.value)
		if err != nil {
			return fmt.Errorf("配置项 %s 必须是有效时长，例如 15s 或 1m", field.name)
		}
		*field.target = duration
	}
	cfg.Address = values.Server.Address
	cfg.AdminToken = values.Auth.AdminToken
	cfg.Proxies = values.Proxy.URLs
	cfg.FailureThreshold = values.Proxy.FailureThreshold
	return nil
}
