// Command openapi 从 Go 注释和结构体生成可直接导入 Apifox 的文档。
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
	return append([]byte("# 由 go run ./cmd/openapi 生成，请修改 Go 注释或结构体。\n"), yml...), nil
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
	if err := parser.ParseAPI(".", "main.go", 0); err != nil {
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
		// 同一个 Update 处理器注册了 PUT 和 PATCH。Swaggo 默认共用同一个操作对象。
		if p.Put != nil && p.Patch != nil && p.Put.Spec == p.Patch.Spec {
			patch := *p.Put.Spec
			patch.OperationID = "patch" + strings.TrimPrefix(patch.OperationID, "update")
			p.Patch = spec.NewExtendable(&patch)
		}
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
				return nil, fmt.Errorf("%s 缺少 @ID", pattern)
			}
			if len(op.Responses.Spec.Response) == 0 {
				return nil, fmt.Errorf("%s 缺少响应定义，请补充 @Success", pattern)
			}
			if other, ok := ids[op.OperationID]; ok {
				return nil, fmt.Errorf("%s 和 %s 的 @ID %s 重复", pattern, other, op.OperationID)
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
		return nil, fmt.Errorf("Swaggo 注释缺少 %v，服务未注册 %v", missing, slices.Sorted(maps.Keys(documented)))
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
