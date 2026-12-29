package config

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
)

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
	doc.Common = newFileConfig(cfg)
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
	// 校验所有环境的字段，仅应用所选环境的覆盖值，保留显式的 false、0 和空值。
	values := doc.Common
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
			values = overrides
		}
	}
	return values.apply(cfg)
}

// YAML 错误可能包含原文和凭据，仅保留文件位置及固定说明。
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
