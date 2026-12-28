package config

import (
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type envVars map[string]string

func (e envVars) get(key string) string { return e[key] }

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFileConfigurationAndOverrides(t *testing.T) {
	path := writeConfig(t, `
server:
  address: "127.0.0.1:9090"
  shutdown_timeout: 20s
auth:
  admin_token: 'file-secret#literal'
proxy:
  urls:
    - "http://a:80" # inline comment
    - 'socks5://b:1080'
  failure_threshold: 5
  cooldown: 1m
outbound:
  request_timeout: 25s
`)
	cfg, err := Load([]string{"-config", path}, func(string) string { return "" }, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != "127.0.0.1:9090" || cfg.AdminToken != "file-secret#literal" || len(cfg.Proxies) != 2 || cfg.FailureThreshold != 5 || cfg.Cooldown != time.Minute || cfg.RequestTimeout != 25*time.Second || cfg.ShutdownTimeout != 20*time.Second {
		t.Fatal("file values were not loaded correctly")
	}
	cfg, err = Load([]string{"-config", path, "-addr", "127.0.0.1:8080", "-proxies", "", "-request-timeout", "15s", "-proxy-failures", "3", "-proxy-cooldown", "30s", "-shutdown-timeout", "10s"}, envVars{"ADV_ADMIN_TOKEN": "env-secret"}.get, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != "127.0.0.1:8080" || cfg.AdminToken != "env-secret" || len(cfg.Proxies) != 0 || cfg.RequestTimeout != 15*time.Second || cfg.FailureThreshold != 3 || cfg.Cooldown != 30*time.Second || cfg.ShutdownTimeout != 10*time.Second {
		t.Fatal("explicit overrides did not win over file values")
	}
}

func TestFileDefaultsAndSelection(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	emptyEnv := func(string) string { return "" }
	if _, err := Load(nil, emptyEnv, io.Discard); err != nil {
		t.Fatalf("absent implicit file: %v", err)
	}
	if _, err := Load([]string{"-config", "missing.yaml"}, emptyEnv, io.Discard); !os.IsNotExist(err) {
		t.Fatalf("explicit missing file: %v", err)
	}
	if err := os.WriteFile("config.yaml", []byte("auth:\n  admin_token: '000123'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(nil, emptyEnv, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AdminToken != "000123" || cfg.Address != "127.0.0.1:8080" || cfg.Cooldown != 30*time.Second {
		t.Fatal("implicit file or defaults not applied")
	}
	if cfg.Log.Level != "info" || cfg.Log.Format != "json" || cfg.Log.Dir != "logs" {
		t.Fatalf("unexpected logging defaults: %+v", cfg.Log)
	}
	cfg, err = Load([]string{"-config", ""}, emptyEnv, io.Discard)
	if err != nil || cfg.AdminToken != "" {
		t.Fatal("file loading was not disabled")
	}
	if _, err := Load([]string{"-config", "missing.yaml", "-h"}, emptyEnv, io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("help requires valid config: %v", err)
	}
}

func TestLogOverrides(t *testing.T) {
	path := writeConfig(t, "log:\n  level: warn\n  format: text\n  dir: output")
	emptyEnv := func(string) string { return "" }
	cfg, err := Load([]string{"-config", path}, emptyEnv, io.Discard)
	if err != nil || cfg.Log.Level != "warn" || cfg.Log.Format != "text" || cfg.Log.Dir != "output" {
		t.Fatalf("file logging settings: %+v, %v", cfg.Log, err)
	}
	cfg, err = Load([]string{"-config", path, "-log-level", "debug", "-log-dir", ""}, emptyEnv, io.Discard)
	if err != nil || cfg.Log.Level != "debug" || cfg.Log.Format != "text" || cfg.Log.Dir != "" {
		t.Fatalf("explicit logging overrides: %+v, %v", cfg.Log, err)
	}
}

func TestInvalidFileConfiguration(t *testing.T) {
	for i, content := range []string{
		"auth:\n  admin_token: \"private-secret",
		"auth:\n  admin_token: ['private-secret']",
		"auth:\n  admin_token: false",
		"auth:\n  admin_token: 000123",
		"auth:\n  admin_token: 'private-secret'\n  admin_token: 'duplicate'",
		"auth:\n  admin_tokne: 'private-secret'",
		"unknown:\n  value: 'private-secret'",
		"proxy:\n  failure_threshold: 0",
		"proxy:\n  failure_threshold: 1.9",
		"proxy:\n  failure_threshold: '3'",
		"proxy:\n  cooldown: 'private-secret'",
		"outbound:\n  request_timeout: 0s",
		"server:\n  shutdown_timeout: -1",
		"server:\n  address: 'private-secret'",
		"log:\n  level: 'private-secret'",
		"log:\n  format: 'private-secret'",
		"log:\n  dir: '  '",
		"log:\n  unknown: 'private-secret'",
		"trace:\n  service_name: ' '",
		"trace:\n  endpoint: 'http://user:private-secret@collector:4318/v1/traces'",
		"trace:\n  endpoint: 'https://collector/v1/traces?token=private-secret'",
		"trace:\n  endpoint: 'http://collector:70000'",
		"trace:\n  sample_ratio: 1.1",
		"trace:\n  sample_ratio: -1",
		"auth:\n  admin_token: 'private-secret'\n---\nproxy:\n  urls: []",
		"auth: {}\nprivate-secret: true",
		"environments:\n  private-secret: {}",
		"environments:\n  dev:\n    log:\n      unknown: private-secret",
		"environments:\n  test:\n    unknown: private-secret",
		"environments:\n  prod: private-secret",
		"[auth]\nadmin_token = 'private-secret'",
	} {
		path := writeConfig(t, content)
		_, err := Load([]string{"-config", path}, func(string) string { return "" }, io.Discard)
		if err == nil {
			t.Errorf("invalid file %d was accepted", i)
			continue
		}
		if strings.Contains(err.Error(), "private-secret") {
			t.Fatal("configuration error exposed secret")
		}
	}
}

func TestTraceConfiguration(t *testing.T) {
	path := writeConfig(t, `
trace:
  service_name: adv-test
  endpoint: http://collector:4318/v1/traces
  sample_ratio: 0.25
`)
	env := envVars{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "https://collector.example/v1/traces"}
	cfg, err := Load([]string{"-config", path}, env.get, io.Discard)
	if err != nil || !cfg.Trace.Enabled || cfg.Trace.ServiceName != "adv-test" || cfg.Trace.SampleRatio != 0.25 ||
		cfg.Trace.Endpoint != env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"] {
		t.Fatalf("unexpected trace settings: %+v, %v", cfg.Trace, err)
	}
	cfg, err = Load([]string{"-config", path, "-trace-enabled=false", "-trace-endpoint", "", "-trace-sample-ratio", "0"}, env.get, io.Discard)
	if err != nil || cfg.Trace.Enabled || cfg.Trace.Endpoint != "" || cfg.Trace.SampleRatio != 0 {
		t.Fatalf("trace flags not applied: %+v, %v", cfg.Trace, err)
	}
}

func TestExplicitFlagsOverrideEnvironmentSection(t *testing.T) {
	path := writeConfig(t, `
trace:
  service_name: example
  endpoint: http://base:4318/v1/traces
log:
  dir: logs
environments:
  test:
    trace:
      sample_ratio: 0.25
    log:
      format: text
    proxy:
      urls: [http://a:80]
`)
	env := envVars{"ADV_ENV": "prod", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://collector:4318/v1/traces"}
	args := []string{
		"-config", path, "-env=test", "-trace-enabled=false", "-trace-endpoint=", "-trace-sample-ratio=0",
		"-addr=:9090", "-addr=:9191", "-log-dir=", "-proxies=",
	}
	cfg, err := Load(args, env.get, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != "test" || cfg.Address != ":9191" || cfg.Log.Dir != "" || cfg.Log.Format != "text" || len(cfg.Proxies) != 0 {
		t.Fatal("environment selection, last flag or explicit empty value was lost")
	}
	if cfg.Trace != (TraceConfig{ServiceName: "example"}) {
		t.Fatal("explicit zero values or inherited trace service name were lost")
	}
}

func TestProjectConfig(t *testing.T) {
	t.Chdir("../..")
	for _, env := range []string{"dev", "test", "prod"} {
		cfg, err := Load([]string{"-env", env}, envVars{}.get, io.Discard)
		if err != nil || cfg.Env != env {
			t.Fatalf("project %s config: %v", env, err)
		}
	}
}

func TestEnvironmentSelection(t *testing.T) {
	t.Chdir(t.TempDir())
	const content = `
server:
  shutdown_timeout: 25s
proxy:
  urls: [http://common:80]
log:
  level: warn
environments:
  dev:
    log:
      dir: dev-only
  test:
    proxy:
      urls: [http://test:80]
    log:
      dir: test-only
  prod:
    proxy:
      urls: []
    log:
      dir: prod-only
    auth:
      admin_token: 'file-token'
`
	if err := os.WriteFile("config.yaml", []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	custom := writeConfig(t, "log:\n  dir: custom")
	cfg, err := Load(nil, envVars{}.get, io.Discard)
	if err != nil || cfg.Env != "dev" || cfg.Log.Dir != "dev-only" || cfg.Log.Level != "warn" || cfg.ShutdownTimeout != 25*time.Second {
		t.Fatalf("unexpected dev defaults: %v", err)
	}
	env := envVars{"ADV_ENV": "test", "ADV_ADMIN_TOKEN": "env-token"}
	cfg, err = Load(nil, env.get, io.Discard)
	if err != nil || cfg.Env != "test" || cfg.Log.Dir != "test-only" || len(cfg.Proxies) != 1 || cfg.Proxies[0] != "http://test:80" {
		t.Fatalf("environment selection or list replacement failed: %v", err)
	}
	cfg, err = Load([]string{"-env", "prod", "-log-level", "error"}, env.get, io.Discard)
	if err != nil || cfg.Env != "prod" || cfg.AdminToken != "env-token" || cfg.Log.Dir != "prod-only" || cfg.Log.Level != "error" || len(cfg.Proxies) != 0 {
		t.Fatalf("explicit environment, token or flag priority failed: %v", err)
	}
	cfg, err = Load([]string{"-config", custom}, env.get, io.Discard)
	if err != nil || cfg.Env != "test" || cfg.Log.Dir != "custom" || cfg.Log.Level != "info" || len(cfg.Proxies) != 0 {
		t.Fatalf("custom config mixed in default files: %v", err)
	}
	cfg, err = Load([]string{"-config", ""}, env.get, io.Discard)
	if err != nil || cfg.Env != "test" || cfg.Log.Dir != "logs" || cfg.AdminToken != "env-token" || len(cfg.Proxies) != 0 {
		t.Fatalf("disabling config files failed: %v", err)
	}
}

func TestEnvironmentWithoutOverrides(t *testing.T) {
	t.Chdir(t.TempDir())
	const content = "log:\n  dir: shared\nenvironments:\n  dev: {}\n  test:\n"
	if err := os.WriteFile("config.yaml", []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	for _, env := range []string{"dev", "test", "prod"} {
		cfg, err := Load([]string{"-env", env}, envVars{}.get, io.Discard)
		if err != nil || cfg.Env != env || cfg.Log.Dir != "shared" {
			t.Errorf("common settings for %s: %v", env, err)
		}
	}
}

func TestInvalidEnvironment(t *testing.T) {
	if _, err := Load(nil, envVars{"ADV_ENV": "../other"}.get, io.Discard); err == nil {
		t.Error("invalid ADV_ENV accepted")
	}
}

func TestLoad(t *testing.T) {
	cfg, err := Load([]string{"-addr", "127.0.0.1:9090", "-proxies", "http://a:80, socks5://b:1080", "-request-timeout", "2s"}, func(key string) string {
		if key == "ADV_ENV" || key == "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT" {
			return ""
		}
		if key != "ADV_ADMIN_TOKEN" {
			t.Fatalf("unexpected environment key: %s", key)
		}
		return "secret"
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != "127.0.0.1:9090" || cfg.RequestTimeout != 2*time.Second || cfg.AdminToken != "secret" || len(cfg.Proxies) != 2 || cfg.Proxies[1] != "socks5://b:1080" {
		t.Fatal("configuration was not loaded correctly")
	}
}

func TestInvalidConfiguration(t *testing.T) {
	for _, args := range [][]string{
		{"-addr", "localhost"}, {"-addr", "localhost:0"}, {"-addr", "localhost:65536"},
		{"-request-timeout", "0s"}, {"-shutdown-timeout", "-1s"},
		{"-proxy-failures", "0"}, {"-proxy-cooldown", "0s"},
		{"-proxies", "http://a:80,"}, {"unexpected"},
		{"-log-level", "verbose"}, {"-log-format", "xml"},
		{"-env", "staging"}, {"-env", ""}, {"-env", "../prod"},
		{"-trace-sample-ratio", "NaN"}, {"-trace-endpoint", "collector:4318"},
	} {
		if _, err := Load(args, func(string) string { return "" }, io.Discard); err == nil {
			t.Errorf("accepted invalid arguments: %v", args)
		}
	}
}
