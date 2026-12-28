package config

import (
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
)

type TraceConfig struct {
	Enabled     bool    `yaml:"enabled"`
	ServiceName string  `yaml:"service_name"`
	Endpoint    string  `yaml:"endpoint"`
	SampleRatio float64 `yaml:"sample_ratio"`
}

func (c TraceConfig) Validate() error {
	if c.Enabled && strings.TrimSpace(c.ServiceName) == "" {
		return errors.New("trace.service_name 不能为空")
	}
	if math.IsNaN(c.SampleRatio) || c.SampleRatio < 0 || c.SampleRatio > 1 {
		return errors.New("trace.sample_ratio 必须在 0 到 1 之间")
	}
	if c.Endpoint == "" {
		return nil
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.HasSuffix(u.Host, ":") {
		return errors.New("trace.endpoint 必须是无凭据、查询参数和片段的 HTTP 或 HTTPS 地址")
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return errors.New("trace.endpoint 端口必须在 1 到 65535 之间")
		}
	}
	return nil
}
