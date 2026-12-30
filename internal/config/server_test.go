package config

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrustedProxyHops(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  trusted_proxy_hops: 2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	getenv := func(string) string { return "" }
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"-config="}, 0},
		{[]string{"-config=" + path}, 2},
		{[]string{"-config=" + path, "-trusted-proxy-hops=0"}, 0},
		{[]string{"-config=", "-trusted-proxy-hops=1"}, 1},
	} {
		cfg, err := Load(tc.args, getenv, io.Discard)
		if err != nil || cfg.Server.TrustedProxyHops != tc.want {
			t.Errorf("%v: hops = %d, want %d, err = %v", tc.args, cfg.Server.TrustedProxyHops, tc.want, err)
		}
	}
	_, err := Load([]string{"-config=", "-trusted-proxy-hops=-1"}, getenv, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "trusted_proxy_hops") {
		t.Fatalf("expected negative hop count to be rejected, got %v", err)
	}
}
