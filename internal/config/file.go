package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"

	"adv/internal/logging"
)

type fileConfig struct {
	Server struct {
		Address         string `yaml:"address"`
		ShutdownTimeout string `yaml:"shutdown_timeout"`
	} `yaml:"server"`
	Auth struct {
		AdminToken fileString `yaml:"admin_token"`
	} `yaml:"auth"`
	MySQL struct {
		Enabled         bool       `yaml:"enabled"`
		Host            fileString `yaml:"host"`
		Port            fileInt    `yaml:"port"`
		Username        fileString `yaml:"username"`
		Password        fileString `yaml:"password"`
		Database        fileString `yaml:"database"`
		TLS             bool       `yaml:"tls"`
		ConnectTimeout  string     `yaml:"connect_timeout"`
		MaxOpenConns    fileInt    `yaml:"max_open_conns"`
		MaxIdleConns    fileInt    `yaml:"max_idle_conns"`
		ConnMaxLifetime string     `yaml:"conn_max_lifetime"`
	} `yaml:"mysql"`
	Proxy struct {
		URLs             []string `yaml:"urls"`
		FailureThreshold fileInt  `yaml:"failure_threshold"`
		Cooldown         string   `yaml:"cooldown"`
	} `yaml:"proxy"`
	Outbound struct {
		RequestTimeout string `yaml:"request_timeout"`
	} `yaml:"outbound"`
	Log   logging.Config `yaml:"log"`
	Trace TraceConfig    `yaml:"trace"`
}

// Reject implicit conversions that could change credentials or truncate
// fractional numbers. Quoted numeric strings retain leading zeros.
type fileString string

func (t *fileString) UnmarshalYAML(node ast.Node) error {
	if node.Type() != ast.StringType {
		return &yaml.UnexpectedNodeTypeError{Actual: node.Type(), Expected: ast.StringType, Token: node.GetToken()}
	}
	return yaml.NodeToValue(node, (*string)(t))
}

type fileInt int

func (n *fileInt) UnmarshalYAML(node ast.Node) error {
	if node.Type() != ast.IntegerType {
		return &yaml.UnexpectedNodeTypeError{Actual: node.Type(), Expected: ast.IntegerType, Token: node.GetToken()}
	}
	return yaml.NodeToValue(node, (*int)(n))
}

func loadFile(path string, explicit bool, cfg *Config) error {
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if !explicit && os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	var doc struct {
		Common       fileConfig          `yaml:",inline"`
		Environments map[string]ast.Node `yaml:"environments"`
	}
	values := &doc.Common
	values.Server.Address = cfg.Address
	values.Server.ShutdownTimeout = cfg.ShutdownTimeout.String()
	values.Auth.AdminToken = fileString(cfg.AdminToken)
	values.MySQL.Enabled = cfg.MySQL.Enabled
	values.MySQL.Host = fileString(cfg.MySQL.Host)
	values.MySQL.Port = fileInt(cfg.MySQL.Port)
	values.MySQL.Username = fileString(cfg.MySQL.Username)
	values.MySQL.Password = fileString(cfg.MySQL.Password)
	values.MySQL.Database = fileString(cfg.MySQL.Database)
	values.MySQL.TLS = cfg.MySQL.TLS
	values.MySQL.ConnectTimeout = cfg.MySQL.ConnectTimeout.String()
	values.MySQL.MaxOpenConns = fileInt(cfg.MySQL.MaxOpenConns)
	values.MySQL.MaxIdleConns = fileInt(cfg.MySQL.MaxIdleConns)
	values.MySQL.ConnMaxLifetime = cfg.MySQL.ConnMaxLifetime.String()
	values.Proxy.URLs = cfg.Proxies
	values.Proxy.FailureThreshold = fileInt(cfg.FailureThreshold)
	values.Proxy.Cooldown = cfg.Cooldown.String()
	values.Outbound.RequestTimeout = cfg.RequestTimeout.String()
	values.Log = cfg.Log
	values.Trace = cfg.Trace
	decoder := yaml.NewDecoder(f, yaml.Strict())
	if err := decoder.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return yamlError(path, err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("配置文件 %s 只能包含一个 YAML 文档", path)
	}
	// Decode over a copy of the common values so that omitted fields inherit
	// defaults and explicit false, zero or empty values still override them.
	for env, node := range doc.Environments {
		if err := validateEnvironment(env); err != nil {
			return fmt.Errorf("配置文件 %s 的 environments 配置错误: %w", path, err)
		}
		if node == nil {
			continue // An empty section inherits all common values.
		}
		overrides := doc.Common
		if err := decoder.DecodeFromNode(node, &overrides); err != nil {
			return yamlError(path, err)
		}
		if env == cfg.Env {
			values = &overrides
		}
	}
	for _, field := range []struct {
		name   string
		value  string
		target *time.Duration
	}{
		{"server.shutdown_timeout", values.Server.ShutdownTimeout, &cfg.ShutdownTimeout},
		{"mysql.connect_timeout", values.MySQL.ConnectTimeout, &cfg.MySQL.ConnectTimeout},
		{"mysql.conn_max_lifetime", values.MySQL.ConnMaxLifetime, &cfg.MySQL.ConnMaxLifetime},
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
	cfg.AdminToken = string(values.Auth.AdminToken)
	cfg.MySQL.Enabled = values.MySQL.Enabled
	cfg.MySQL.Host = string(values.MySQL.Host)
	cfg.MySQL.Port = int(values.MySQL.Port)
	cfg.MySQL.Username = string(values.MySQL.Username)
	cfg.MySQL.Password = string(values.MySQL.Password)
	cfg.MySQL.Database = string(values.MySQL.Database)
	cfg.MySQL.TLS = values.MySQL.TLS
	cfg.MySQL.MaxOpenConns = int(values.MySQL.MaxOpenConns)
	cfg.MySQL.MaxIdleConns = int(values.MySQL.MaxIdleConns)
	cfg.Proxies = values.Proxy.URLs
	cfg.FailureThreshold = int(values.Proxy.FailureThreshold)
	cfg.Log = values.Log
	cfg.Trace = values.Trace
	return nil
}

// Parser errors can quote source lines with credentials. Keep only the location
// and a fixed description, including for unknown or duplicate keys.
func yamlError(path string, err error) error {
	var parseErr yaml.Error
	if !errors.As(err, &parseErr) {
		return fmt.Errorf("无法解析配置文件 %s", path)
	}
	reason := "格式或字段类型错误"
	switch parseErr.(type) {
	case *yaml.UnknownFieldError:
		reason = "包含未知配置项"
	case *yaml.DuplicateKeyError:
		reason = "包含重复配置项"
	}
	if token := parseErr.GetToken(); token != nil && token.Position != nil {
		return fmt.Errorf("配置文件 %s 第 %d 行第 %d 列%s", path, token.Position.Line, token.Position.Column, reason)
	}
	return fmt.Errorf("配置文件 %s %s", path, reason)
}
