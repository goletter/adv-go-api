package config

import (
	"fmt"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"

	"adv/internal/logging"
)

// fileConfig 描述 YAML 的字段及原始类型。时长只在选定运行环境后解析。
type fileConfig struct {
	Server struct {
		Address           string  `yaml:"address"`
		TrustedProxyHops  fileInt `yaml:"trusted_proxy_hops"`
		ReadHeaderTimeout string  `yaml:"read_header_timeout"`
		ReadTimeout       string  `yaml:"read_timeout"`
		WriteTimeout      string  `yaml:"write_timeout"`
		IdleTimeout       string  `yaml:"idle_timeout"`
		MaxHeaderBytes    fileInt `yaml:"max_header_bytes"`
		ShutdownTimeout   string  `yaml:"shutdown_timeout"`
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
	Redis struct {
		Enabled        bool       `yaml:"enabled"`
		Host           fileString `yaml:"host"`
		Port           fileInt    `yaml:"port"`
		Username       fileString `yaml:"username"`
		Password       fileString `yaml:"password"`
		DB             fileInt    `yaml:"db"`
		TLS            bool       `yaml:"tls"`
		ConnectTimeout string     `yaml:"connect_timeout"`
	} `yaml:"redis"`
	RabbitMQ struct {
		Enabled        bool       `yaml:"enabled"`
		Host           fileString `yaml:"host"`
		Port           fileInt    `yaml:"port"`
		Username       fileString `yaml:"username"`
		Password       fileString `yaml:"password"`
		VHost          fileString `yaml:"vhost"`
		TLS            bool       `yaml:"tls"`
		ConnectTimeout string     `yaml:"connect_timeout"`
	} `yaml:"rabbitmq"`
	Scheduler SchedulerConfig `yaml:"scheduler"`
	Proxy     struct {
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

func newFileConfig(cfg *Config) fileConfig {
	var values fileConfig
	values.Server.Address = cfg.Server.Address
	values.Server.TrustedProxyHops = fileInt(cfg.Server.TrustedProxyHops)
	values.Server.ReadHeaderTimeout = cfg.Server.ReadHeaderTimeout.String()
	values.Server.ReadTimeout = cfg.Server.ReadTimeout.String()
	values.Server.WriteTimeout = cfg.Server.WriteTimeout.String()
	values.Server.IdleTimeout = cfg.Server.IdleTimeout.String()
	values.Server.MaxHeaderBytes = fileInt(cfg.Server.MaxHeaderBytes)
	values.Server.ShutdownTimeout = cfg.Server.ShutdownTimeout.String()
	values.Auth.AdminToken = fileString(cfg.Auth.AdminToken)
	values.RabbitMQ.Enabled = cfg.RabbitMQ.Enabled
	values.RabbitMQ.Host = fileString(cfg.RabbitMQ.Host)
	values.RabbitMQ.Port = fileInt(cfg.RabbitMQ.Port)
	values.RabbitMQ.Username = fileString(cfg.RabbitMQ.Username)
	values.RabbitMQ.Password = fileString(cfg.RabbitMQ.Password)
	values.RabbitMQ.VHost = fileString(cfg.RabbitMQ.VHost)
	values.RabbitMQ.TLS = cfg.RabbitMQ.TLS
	values.RabbitMQ.ConnectTimeout = cfg.RabbitMQ.ConnectTimeout.String()
	values.Scheduler = cfg.Scheduler
	values.Redis.Enabled = cfg.Redis.Enabled
	values.Redis.Host = fileString(cfg.Redis.Host)
	values.Redis.Port = fileInt(cfg.Redis.Port)
	values.Redis.Username = fileString(cfg.Redis.Username)
	values.Redis.Password = fileString(cfg.Redis.Password)
	values.Redis.DB = fileInt(cfg.Redis.DB)
	values.Redis.TLS = cfg.Redis.TLS
	values.Redis.ConnectTimeout = cfg.Redis.ConnectTimeout.String()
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
	values.Proxy.URLs = cfg.Proxy.URLs
	values.Proxy.FailureThreshold = fileInt(cfg.Proxy.FailureThreshold)
	values.Proxy.Cooldown = cfg.Proxy.Cooldown.String()
	values.Outbound.RequestTimeout = cfg.Outbound.RequestTimeout.String()
	values.Log = cfg.Log
	values.Trace = cfg.Trace
	return values
}

func (values fileConfig) apply(cfg *Config) error {
	for _, field := range []struct {
		name   string
		value  string
		target *time.Duration
	}{
		{"server.read_header_timeout", values.Server.ReadHeaderTimeout, &cfg.Server.ReadHeaderTimeout},
		{"server.read_timeout", values.Server.ReadTimeout, &cfg.Server.ReadTimeout},
		{"server.write_timeout", values.Server.WriteTimeout, &cfg.Server.WriteTimeout},
		{"server.idle_timeout", values.Server.IdleTimeout, &cfg.Server.IdleTimeout},
		{"server.shutdown_timeout", values.Server.ShutdownTimeout, &cfg.Server.ShutdownTimeout},
		{"rabbitmq.connect_timeout", values.RabbitMQ.ConnectTimeout, &cfg.RabbitMQ.ConnectTimeout},
		{"redis.connect_timeout", values.Redis.ConnectTimeout, &cfg.Redis.ConnectTimeout},
		{"mysql.connect_timeout", values.MySQL.ConnectTimeout, &cfg.MySQL.ConnectTimeout},
		{"mysql.conn_max_lifetime", values.MySQL.ConnMaxLifetime, &cfg.MySQL.ConnMaxLifetime},
		{"proxy.cooldown", values.Proxy.Cooldown, &cfg.Proxy.Cooldown},
		{"outbound.request_timeout", values.Outbound.RequestTimeout, &cfg.Outbound.RequestTimeout},
	} {
		duration, err := time.ParseDuration(field.value)
		if err != nil {
			return fmt.Errorf("配置项 %s 必须是有效时长，例如 15s 或 1m", field.name)
		}
		*field.target = duration
	}
	cfg.Server.Address = values.Server.Address
	cfg.Server.TrustedProxyHops = int(values.Server.TrustedProxyHops)
	cfg.Server.MaxHeaderBytes = int(values.Server.MaxHeaderBytes)
	cfg.Auth.AdminToken = string(values.Auth.AdminToken)
	cfg.RabbitMQ.Enabled = values.RabbitMQ.Enabled
	cfg.RabbitMQ.Host = string(values.RabbitMQ.Host)
	cfg.RabbitMQ.Port = int(values.RabbitMQ.Port)
	cfg.RabbitMQ.Username = string(values.RabbitMQ.Username)
	cfg.RabbitMQ.Password = string(values.RabbitMQ.Password)
	cfg.RabbitMQ.VHost = string(values.RabbitMQ.VHost)
	cfg.RabbitMQ.TLS = values.RabbitMQ.TLS
	cfg.Scheduler = values.Scheduler
	cfg.Redis.Enabled = values.Redis.Enabled
	cfg.Redis.Host = string(values.Redis.Host)
	cfg.Redis.Port = int(values.Redis.Port)
	cfg.Redis.Username = string(values.Redis.Username)
	cfg.Redis.Password = string(values.Redis.Password)
	cfg.Redis.DB = int(values.Redis.DB)
	cfg.Redis.TLS = values.Redis.TLS
	cfg.MySQL.Enabled = values.MySQL.Enabled
	cfg.MySQL.Host = string(values.MySQL.Host)
	cfg.MySQL.Port = int(values.MySQL.Port)
	cfg.MySQL.Username = string(values.MySQL.Username)
	cfg.MySQL.Password = string(values.MySQL.Password)
	cfg.MySQL.Database = string(values.MySQL.Database)
	cfg.MySQL.TLS = values.MySQL.TLS
	cfg.MySQL.MaxOpenConns = int(values.MySQL.MaxOpenConns)
	cfg.MySQL.MaxIdleConns = int(values.MySQL.MaxIdleConns)
	cfg.Proxy.URLs = values.Proxy.URLs
	cfg.Proxy.FailureThreshold = int(values.Proxy.FailureThreshold)
	cfg.Log = values.Log
	cfg.Trace = values.Trace
	return nil
}
