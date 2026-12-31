package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"adv/internal/router"
)

func TestOpenAPI(t *testing.T) {
	t.Chdir("../..")
	doc, err := generate(router.Patterns())
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	yml, err := yamlDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(yml, want) {
		t.Error("docs/openapi.yaml 已过期，请执行 go run ./cmd/openapi")
	}

	var api struct {
		Security []map[string][]string
		Paths    map[string]map[string]struct {
			Security  []map[string][]string
			Responses map[string]json.RawMessage
		}
		Components struct {
			Schemas map[string]struct{ Properties map[string]json.RawMessage }
		}
	}
	if err := json.Unmarshal(doc, &api); err != nil {
		t.Fatal(err)
	}
	if len(api.Security) != 1 || api.Security[0]["adminToken"] == nil {
		t.Fatal("缺少全局 adminToken 鉴权")
	}
	for path, ops := range api.Paths {
		for method, op := range ops {
			if !strings.HasPrefix(path, "/api/") {
				if op.Security == nil || len(op.Security) != 0 {
					t.Errorf("%s %s 应通过 security: [] 显式关闭鉴权", method, path)
				}
				continue
			}
			if op.Security != nil {
				t.Errorf("%s %s 应继承全局鉴权", method, path)
			}
			for _, code := range []string{"200", "401", "500", "503"} {
				if op.Responses[code] == nil {
					t.Errorf("%s %s 缺少 %s 响应", method, path, code)
				}
			}
		}
	}
	fields := api.Components.Schemas["AccountDemandWrite"].Properties
	if fields["order_no"] == nil || fields["id"] != nil || fields["created_at"] != nil || fields["updated_at"] != nil {
		t.Error("账户需求可写字段与只读字段未正确区分")
	}
	report := api.Paths["/api/v1/account-insights"]["get"].Responses["200"]
	for _, want := range []string{"oneOf", "response.Body-service_AccountInsightPage", "response.Body-array_model_AccountInsight"} {
		if !bytes.Contains(report, []byte(want)) {
			t.Errorf("账户报表分页响应缺少 %s", want)
		}
	}
}

func TestGenerateReportsRouteDifferences(t *testing.T) {
	t.Chdir("../..")
	patterns := router.Patterns()
	i := slices.Index(patterns, "GET /healthz")
	if i < 0 {
		t.Fatal("未找到健康检查路由")
	}
	patterns[i] = "POST /healthz"
	doc, err := generate(patterns)
	if err == nil || doc != nil || !strings.Contains(err.Error(), "POST /healthz") || !strings.Contains(err.Error(), "GET /healthz") {
		t.Fatalf("应停止导出并同时提示缺少和多出的接口，得到 %v", err)
	}
}
