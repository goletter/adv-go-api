// Package config loads and validates service startup configuration.
package config

import (
	"io"
	"time"

	"adv/internal/logging"
)

type Config struct {
	Env string

	Address         string
	ShutdownTimeout time.Duration
	AdminToken      string

	Proxies          []string
	FailureThreshold int
	Cooldown         time.Duration
	RequestTimeout   time.Duration

	MySQL MySQLConfig
	Log   logging.Config
	Trace TraceConfig
}

func defaults() Config {
	return Config{
		Env:              "dev",
		Address:          "127.0.0.1:8080",
		ShutdownTimeout:  10 * time.Second,
		FailureThreshold: 3,
		Cooldown:         30 * time.Second,
		RequestTimeout:   15 * time.Second,
		MySQL:            defaultMySQL(),
		Log:              logging.Config{Level: "info", Format: "json", Dir: "logs"},
		Trace:            TraceConfig{Enabled: true, ServiceName: "adv-api", SampleRatio: 1},
	}
}

// Load selects the environment first, then layers YAML, environment variables
// and explicitly supplied flags on top of the built-in defaults.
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

	overrideEnv(&cfg.AdminToken, getenv("ADV_ADMIN_TOKEN"))
	if err := cfg.MySQL.applyEnv(getenv); err != nil {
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
