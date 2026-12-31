package config

import (
	"errors"
	"flag"
	"io"
	"strings"
)

type commandLine struct {
	path         string
	explicitFile bool
	explicitEnv  bool
	overrides    []func() error
}

func (cli commandLine) apply() error {
	for _, set := range cli.overrides {
		if err := set(); err != nil {
			return err
		}
	}
	return nil
}

type flagSetters map[string]func() error

// Bind each typed flag once. Only explicitly supplied values are applied, so
// false, zero and empty strings can override non-empty file settings.
func bind[T any](setters flagSetters, define func(string, T, string) *T, name string, dst *T, usage string) {
	value := define(name, *dst, usage)
	setters[name] = func() error {
		*dst = *value
		return nil
	}
}

func parseFlags(cfg *Config, args []string, output io.Writer) (commandLine, error) {
	var cli commandLine
	fs := flag.NewFlagSet("adv-api", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(&cfg.Env, "env", cfg.Env, "运行环境 (dev/test/prod)，优先于 ADV_ENV")
	fs.StringVar(&cli.path, "config", "config.yaml", "YAML 配置文件路径，空字符串表示不读取文件")

	setters := make(flagSetters)
	bind(setters, fs.String, "addr", &cfg.Server.Address, "HTTP 服务监听地址")
	bind(setters, fs.Int, "trusted-proxy-hops", &cfg.Server.TrustedProxyHops, "请求日志信任的反向代理跳数，0 表示忽略转发头")
	bind(setters, fs.Duration, "shutdown-timeout", &cfg.Server.ShutdownTimeout, "服务优雅关闭超时")
	bind(setters, fs.Bool, "rabbitmq-enabled", &cfg.RabbitMQ.Enabled, "启用 RabbitMQ 连接")
	bind(setters, fs.Bool, "scheduler-enabled", &cfg.Scheduler.Enabled, "启用定时任务")
	bind(setters, fs.Bool, "redis-enabled", &cfg.Redis.Enabled, "启用 Redis 连接")
	bind(setters, fs.Bool, "mysql-enabled", &cfg.MySQL.Enabled, "启用 MySQL 数据库连接")

	proxies := fs.String("proxies", "", "初始代理 URL，多个用英文逗号分隔")
	setters["proxies"] = func() error {
		urls, err := parseProxies(*proxies)
		if err != nil {
			return err
		}
		cfg.Proxy.URLs = urls
		return nil
	}
	bind(setters, fs.Int, "proxy-failures", &cfg.Proxy.FailureThreshold, "代理进入冷却的连续失败次数")
	bind(setters, fs.Duration, "proxy-cooldown", &cfg.Proxy.Cooldown, "代理失败冷却时间")
	bind(setters, fs.Duration, "request-timeout", &cfg.Outbound.RequestTimeout, "出站请求超时")

	bind(setters, fs.String, "log-level", &cfg.Log.Level, "最低日志级别 (debug/info/warn/error)")
	bind(setters, fs.String, "log-format", &cfg.Log.Format, "终端日志格式 (json/text)，文件固定为 JSON Lines")
	bind(setters, fs.String, "log-dir", &cfg.Log.Dir, "日志目录，空字符串表示仅输出到标准错误")

	bind(setters, fs.Bool, "trace-enabled", &cfg.Trace.Enabled, "启用 HTTP 链路追踪")
	bind(setters, fs.String, "trace-endpoint", &cfg.Trace.Endpoint, "OTLP/HTTP 追踪地址，空字符串关闭上报")
	bind(setters, fs.Float64, "trace-sample-ratio", &cfg.Trace.SampleRatio, "新链路采样比例 (0 到 1)")

	if err := fs.Parse(args); err != nil {
		return cli, err
	}
	if fs.NArg() != 0 {
		return cli, errors.New("不支持位置参数，请使用 -h 查看启动参数")
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "env":
			cli.explicitEnv = true
		case "config":
			cli.explicitFile = true
		default:
			cli.overrides = append(cli.overrides, setters[f.Name])
		}
	})
	return cli, nil
}

func parseProxies(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	urls := strings.Split(value, ",")
	for i := range urls {
		urls[i] = strings.TrimSpace(urls[i])
		if urls[i] == "" {
			return nil, errors.New("代理列表不能包含空地址")
		}
	}
	return urls, nil
}
