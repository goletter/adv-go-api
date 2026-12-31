// Package config 负责加载、合并和校验启动配置。
package config

import (
	"io"
	"time"

	"adv/internal/logging"
)

// Config 与配置文件的分组一致，运行期间只读。
type Config struct {
	Env       string
	Server    ServerConfig
	Auth      AuthConfig
	MySQL     MySQLConfig
	Redis     RedisConfig
	RabbitMQ  RabbitMQConfig
	Scheduler SchedulerConfig
	Proxy     ProxyConfig
	Outbound  OutboundConfig
	Log       logging.Config
	Trace     TraceConfig
}

type AuthConfig struct {
	AdminToken string
}

type ProxyConfig struct {
	URLs             []string
	FailureThreshold int
	Cooldown         time.Duration
}

type OutboundConfig struct {
	RequestTimeout time.Duration
}

func defaults() Config {
	return Config{
		Env:       "dev",
		Server:    defaultServer(),
		MySQL:     defaultMySQL(),
		Redis:     defaultRedis(),
		RabbitMQ:  defaultRabbitMQ(),
		Scheduler: defaultScheduler(),
		Proxy:     ProxyConfig{FailureThreshold: 3, Cooldown: 30 * time.Second},
		Outbound:  OutboundConfig{RequestTimeout: 15 * time.Second},
		Log:       logging.Config{Level: "info", Format: "json", Dir: "logs"},
		Trace:     TraceConfig{Enabled: true, ServiceName: "adv-api", SampleRatio: 1},
	}
}

// Load 先确定环境，再按默认值、YAML、环境变量、命令行参数的顺序覆盖。
func Load(args []string, getenv func(string) string, output io.Writer) (Config, error) {
	cfg := defaults()
	cli, err := parseFlags(&cfg, args, output)
	if err != nil {
		return cfg, err
	}
	if !cli.explicitEnv {
		overrideEnv(&cfg.Env, getenv("ADV_ENV"))
	}
	if err := validateEnvironment(cfg.Env); err != nil {
		return cfg, err
	}
	if err := loadFile(cli.path, cli.explicitFile, &cfg); err != nil {
		return cfg, err
	}

	overrideEnv(&cfg.Auth.AdminToken, getenv("ADV_ADMIN_TOKEN"))
	if err := cfg.MySQL.applyEnv(getenv); err != nil {
		return cfg, err
	}
	if err := cfg.Redis.applyEnv(getenv); err != nil {
		return cfg, err
	}
	if err := cfg.RabbitMQ.applyEnv(getenv); err != nil {
		return cfg, err
	}
	if err := cfg.Scheduler.applyEnv(getenv); err != nil {
		return cfg, err
	}
	overrideEnv(&cfg.Trace.Endpoint, getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"))
	if err := cli.apply(); err != nil {
		return cfg, err
	}
	return cfg, cfg.Validate()
}

func overrideEnv(target *string, value string) {
	if value != "" {
		*target = value
	}
}
