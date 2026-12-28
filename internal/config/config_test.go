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

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFileConfigurationAndOverrides(t *testing.T) {
	path := writeConfig(t, `
[server]
address = "127.0.0.1:9090"
shutdown_timeout = "20s"
[auth]
admin_token = 'file-secret#literal'
[proxy]
urls = [
  "http://a:80", # inline comment
  'socks5://b:1080',
]
failure_threshold = 5
cooldown = "1m"
[outbound]
request_timeout = "25s"
`)
	cfg, err := Load([]string{"-config", path}, func(string) string { return "" }, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != "127.0.0.1:9090" || cfg.AdminToken != "file-secret#literal" || len(cfg.Proxies) != 2 || cfg.FailureThreshold != 5 || cfg.Cooldown != time.Minute || cfg.RequestTimeout != 25*time.Second || cfg.ShutdownTimeout != 20*time.Second {
		t.Fatal("file values were not loaded correctly")
	}
	cfg, err = Load([]string{"-config", path, "-addr", "127.0.0.1:8080", "-proxies", "", "-request-timeout", "15s", "-proxy-failures", "3", "-proxy-cooldown", "30s", "-shutdown-timeout", "10s"}, func(string) string { return "env-secret" }, io.Discard)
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
	if _, err := Load([]string{"-config", "missing.toml"}, emptyEnv, io.Discard); !os.IsNotExist(err) {
		t.Fatalf("explicit missing file: %v", err)
	}
	if err := os.WriteFile("config.toml", []byte("[auth]\nadmin_token = 'local-secret'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(nil, emptyEnv, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AdminToken != "local-secret" || cfg.Address != "127.0.0.1:8080" || cfg.Cooldown != 30*time.Second {
		t.Fatal("implicit file or defaults not applied")
	}
	cfg, err = Load([]string{"-config", ""}, emptyEnv, io.Discard)
	if err != nil || cfg.AdminToken != "" {
		t.Fatal("file loading was not disabled")
	}
	if _, err := Load([]string{"-config", "missing.toml", "-h"}, emptyEnv, io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("help requires valid config: %v", err)
	}
}

func TestInvalidFileConfiguration(t *testing.T) {
	for _, content := range []string{
		"[auth]\nadmin_token = \"private-secret",
		"[auth]\nadmin_token = ['private-secret']",
		"[auth]\nadmin_token = 'private-secret'\nadmin_token = 'duplicate'",
		"[auth]\nadmin_tokne = 'private-secret'",
		"[unknown]\nvalue = 'private-secret'",
		"[proxy]\nfailure_threshold = 0",
		"[proxy]\ncooldown = 'private-secret'",
		"[outbound]\nrequest_timeout = '0s'",
		"[server]\nshutdown_timeout = -1",
		"[server]\naddress = 'private-secret'",
	} {
		path := writeConfig(t, content)
		_, err := Load([]string{"-config", path}, func(string) string { return "" }, io.Discard)
		if err == nil {
			t.Fatal("invalid file was accepted")
		}
		if strings.Contains(err.Error(), "private-secret") {
			t.Fatal("configuration error exposed secret")
		}
	}
}

func TestProjectConfig(t *testing.T) {
	if _, err := Load([]string{"-config", "../../config.toml"}, func(string) string { return "" }, io.Discard); err != nil {
		t.Fatalf("project config is invalid: %v", err)
	}
}

func TestLoad(t *testing.T) {
	cfg, err := Load([]string{"-addr", "127.0.0.1:9090", "-proxies", "http://a:80, socks5://b:1080", "-request-timeout", "2s"}, func(key string) string {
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
	} {
		if _, err := Load(args, func(string) string { return "" }, io.Discard); err == nil {
			t.Errorf("accepted invalid arguments: %v", args)
		}
	}
}
