// Command openapi 从注册路由和结构体生成可直接导入 Apifox 的文档。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/sv-tools/openapi/spec"
	"github.com/swaggo/swag/v2"

	"adv/internal/router"
)

// @title adv-api
// @version v1
// @description 账户需求管理、账户报表和广告报表查询与导出、内存代理管理和公开健康检查。管理接口需提供 Bearer 令牌。
// @servers.url http://127.0.0.1:8080
// @servers.description 本机默认地址
// @tag.name 系统
// @tag.name 账户需求
// @tag.name 账户报表
// @tag.name 广告报表
// @tag.name 代理管理
// @security adminToken
// @securityDefinitions.bearerauth adminToken
// @description 使用服务启动时配置的管理令牌，Bearer Token 输入框只填令牌原值。
func main() {
	patterns := router.Patterns()
	data, err := generate(patterns)
	if err != nil {
		log.Fatal(err)
	}
	yml, err := yamlDocument(data)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("docs/openapi.yaml", yml, 0644); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("docs/openapi.json", data, 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("已生成 docs/openapi.yaml 和 docs/openapi.json，共 %d 个接口\n", len(patterns))
}

func yamlDocument(data []byte) ([]byte, error) {
	yml, err := yaml.JSONToYAML(data)
	if err != nil {
		return nil, err
	}
	return append([]byte("# 由 go run ./cmd/openapi 生成，请修改路由、结构体或 cmd/openapi 中的接口说明。\n"), yml...), nil
}

func generate(patterns []string) ([]byte, error) {
	parser := swag.New(
		swag.GenerateOpenAPI3Doc(true),
		swag.SetStrict(true),
		swag.SetExcludedDirsAndFiles("examples,cmd,test.go"),
		swag.SetDebugger(log.New(io.Discard, "", 0)),
	)
	parser.ParseInternal = true
	parser.RequiredByDefault = true
	if err := parser.ParseAPI(".", "cmd/openapi/main.go", 0); err != nil {
		return nil, err
	}
	if err := parseOperations(parser, router.Routes()); err != nil {
		return nil, err
	}
	doc := parser.GetOpenAPI()
	if doc.ExternalDocs != nil && doc.ExternalDocs.Spec.URL == "" {
		doc.ExternalDocs = nil
	}
	if err := prepareComponents(doc.Components.Spec); err != nil {
		return nil, err
	}

	documented := make(map[string]bool)
	ids := make(map[string]string)
	for path, item := range doc.Paths.Spec.Paths {
		p := item.Spec.Spec
		for method, entry := range map[string]*spec.Extendable[spec.Operation]{
			"GET": p.Get, "POST": p.Post, "PUT": p.Put, "PATCH": p.Patch, "DELETE": p.Delete,
			"HEAD": p.Head, "OPTIONS": p.Options, "TRACE": p.Trace,
		} {
			if entry == nil {
				continue
			}
			pattern := method + " " + path
			op := entry.Spec
			if op.OperationID == "" {
				return nil, fmt.Errorf("%s 缺少 operationId", pattern)
			}
			if len(op.Responses.Spec.Response) == 0 {
				return nil, fmt.Errorf("%s 缺少响应定义，请检查返回类型", pattern)
			}
			if other, ok := ids[op.OperationID]; ok {
				return nil, fmt.Errorf("%s 和 %s 的 operationId %s 重复", pattern, other, op.OperationID)
			}
			ids[op.OperationID] = pattern
			documented[pattern] = true
			admin := strings.HasPrefix(path, "/api/")
			if !admin {
				// 公共接口必须显式输出 security: []，否则会继承全局鉴权。
				// Swaggo 的 Security 带 omitempty，空切片需通过扩展字段保留。
				if entry.Extensions == nil {
					entry.Extensions = make(map[string]any)
				}
				entry.Extensions["security"] = []spec.SecurityRequirement{}
			}
			prepareOperation(op, method, admin, doc.Components.Spec)
		}
	}

	var missing []string
	for _, pattern := range patterns {
		if !documented[pattern] {
			missing = append(missing, pattern)
		}
		delete(documented, pattern)
	}
	if len(missing) > 0 || len(documented) > 0 {
		return nil, fmt.Errorf("生成文档缺少 %v，服务未注册 %v", missing, slices.Sorted(maps.Keys(documented)))
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
