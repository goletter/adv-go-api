// Package config loads and validates service startup configuration.
package config

import (
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address          string
	AdminToken       string
	Proxies          []string
	FailureThreshold int
	Cooldown         time.Duration
	RequestTimeout   time.Duration
	ShutdownTimeout  time.Duration
}

// Load applies defaults, config.toml, ADV_ADMIN_TOKEN, and explicit flags in
// that order. An absent implicit config.toml is allowed; an explicitly selected
// file must exist. -config "" disables file loading.
func Load(args []string, getenv func(string) string, output io.Writer) (Config, error) {
	var cli Config
	flags := flag.NewFlagSet("adv-api", flag.ContinueOnError)
	flags.SetOutput(output)
	path := flags.String("config", "config.toml", "TOML 配置文件路径，空字符串表示不读取文件")
	flags.StringVar(&cli.Address, "addr", "127.0.0.1:8080", "HTTP 服务监听地址")
	proxies := flags.String("proxies", "", "初始代理 URL，多个用英文逗号分隔")
	flags.IntVar(&cli.FailureThreshold, "proxy-failures", 3, "代理进入冷却的连续失败次数")
	flags.DurationVar(&cli.Cooldown, "proxy-cooldown", 30*time.Second, "代理失败冷却时间")
	flags.DurationVar(&cli.RequestTimeout, "request-timeout", 15*time.Second, "出站请求超时")
	flags.DurationVar(&cli.ShutdownTimeout, "shutdown-timeout", 10*time.Second, "服务优雅关闭超时")
	// Capture defaults before parsing so unspecified flags never overwrite file values.
	cfg := cli
	if err := flags.Parse(args); err != nil {
		return cfg, err
	}
	if flags.NArg() != 0 {
		return cfg, fmt.Errorf("不支持位置参数，请使用 -h 查看启动参数")
	}
	explicit := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	if *path != "" {
		if err := loadFile(*path, &cfg); err != nil && !(os.IsNotExist(err) && !explicit["config"]) {
			return cfg, err
		}
	}
	if token := getenv("ADV_ADMIN_TOKEN"); token != "" {
		cfg.AdminToken = token
	}
	if explicit["addr"] {
		cfg.Address = cli.Address
	}
	if explicit["proxy-failures"] {
		cfg.FailureThreshold = cli.FailureThreshold
	}
	if explicit["proxy-cooldown"] {
		cfg.Cooldown = cli.Cooldown
	}
	if explicit["request-timeout"] {
		cfg.RequestTimeout = cli.RequestTimeout
	}
	if explicit["shutdown-timeout"] {
		cfg.ShutdownTimeout = cli.ShutdownTimeout
	}
	if explicit["proxies"] {
		cfg.Proxies = nil
	}
	if explicit["proxies"] && strings.TrimSpace(*proxies) != "" {
		for _, address := range strings.Split(*proxies, ",") {
			address = strings.TrimSpace(address)
			if address == "" {
				return cfg, fmt.Errorf("代理列表不能包含空地址")
			}
			cfg.Proxies = append(cfg.Proxies, address)
		}
	}
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	_, port, err := net.SplitHostPort(c.Address)
	if err != nil {
		return fmt.Errorf("监听地址必须采用 host:port 格式")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("监听端口必须在 1 到 65535 之间")
	}
	if c.FailureThreshold <= 0 || c.Cooldown <= 0 || c.RequestTimeout <= 0 || c.ShutdownTimeout <= 0 {
		return fmt.Errorf("失败阈值和超时配置必须大于零")
	}
	if strings.ContainsAny(c.AdminToken, " \t\r\n") {
		return fmt.Errorf("管理令牌不能包含空白字符")
	}
	return nil
}
