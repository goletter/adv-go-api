package main

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/sv-tools/openapi/spec"
	"github.com/swaggo/swag/v2"
)

const jsonType = "application/json"

func schemaRef(name string) *spec.RefOrSpec[spec.Schema] {
	return spec.NewSchemaRef(spec.NewRef("#/components/schemas/" + name))
}

func prepareComponents(c *spec.Components) error {
	for _, schema := range c.Schemas {
		for _, field := range schema.Spec.Properties {
			normalizeField(field.Spec)
		}
	}
	if err := responseSchemas(c); err != nil {
		return err
	}
	if demand := c.Schemas["model.AccountDemand"]; demand != nil {
		// 新增和修改共用可写字段。只读列由数据库生成。
		write := swag.PrimitiveSchemaV3("object")
		write.Spec.Properties = maps.Clone(demand.Spec.Properties)
		maps.DeleteFunc(write.Spec.Properties, func(_ string, field *spec.RefOrSpec[spec.Schema]) bool {
			return field.Spec != nil && field.Spec.ReadOnly
		})
		write.Spec.AdditionalProperties = spec.NewBoolOrSchema(false, nil)
		write.Spec.MinProperties = new(1)
		c.WithRefOrSpec("AccountDemandWrite", write)
	}
	if proxy := c.Schemas["request.ProxyInput"]; proxy != nil {
		proxy.Spec.AdditionalProperties = spec.NewBoolOrSchema(false, nil)
	}

	c.WithRefOrSpec("RequestID", header("服务进程内分配的请求 ID", "1"))
	trace := header("关闭追踪时省略", "11112222333344445555666677778888")
	trace.Spec.Spec.Schema.Spec.Pattern = "^[0-9a-f]{32}$"
	c.WithRefOrSpec("TraceID", trace)
	cache := header("禁止缓存", "no-store")
	cache.Spec.Spec.Schema.Spec.Enum = []any{"no-store"}
	c.WithRefOrSpec("NoStore", cache)
	for code, description := range map[string]string{
		"400": "参数或请求体无效", "401": "管理令牌无效", "404": "请求的记录或代理不存在",
		"409": "需求单号已存在", "500": "服务内部错误", "503": "尚未配置管理令牌，或接口依赖的 MySQL 未启用",
	} {
		r := spec.NewResponseSpec()
		r.Spec.Spec.Description = description
		r.Spec.Spec.Content = map[string]*spec.Extendable[spec.MediaType]{
			jsonType: spec.NewExtendable(&spec.MediaType{Schema: schemaRef("response.Error")}),
		}
		r.Spec.Spec.Headers = headers(true)
		if code == "401" {
			r.Spec.Spec.Headers["WWW-Authenticate"] = header("认证方式", "Bearer")
		}
		c.WithRefOrSpec("Error"+code, r)
	}
	return nil
}

// 将各个 Body[T] 重复的字段提取为一个公共组件，每个成功响应只需声明 data。
func responseSchemas(c *spec.Components) error {
	empty := c.Schemas["response.Empty"]
	if empty == nil || empty.Spec.Properties["data"] == nil {
		return fmt.Errorf("缺少 response.Empty.data 定义")
	}
	empty.Spec.Properties["data"] = swag.PrimitiveSchemaV3("null")
	failure := *empty.Spec
	failure.Properties["code"].Spec.Enum = []any{400, 401, 404, 405, 409, 500, 503}
	failure.Properties["message"].Spec.Example = "page 必须是正整数"
	c.WithRefOrSpec("response.Error", spec.NewRefOrSpec(nil, &failure))

	base := *empty.Spec
	base.Properties = maps.Clone(base.Properties)
	delete(base.Properties, "data")
	base.Properties["code"] = swag.PrimitiveSchemaV3("integer")
	base.Properties["code"].Spec.Enum = []any{200}
	base.Properties["message"] = swag.PrimitiveSchemaV3("string")
	base.Properties["message"].Spec.Enum = []any{""}
	base.Required = slices.DeleteFunc(slices.Clone(base.Required), func(k string) bool { return k == "data" })
	c.WithRefOrSpec("response.Success", spec.NewRefOrSpec(nil, &base))

	for name, schema := range c.Schemas {
		if name != "response.Empty" && !strings.HasPrefix(name, "response.Body-") {
			continue
		}
		s := schema.Spec
		s.AllOf = []*spec.RefOrSpec[spec.Schema]{schemaRef("response.Success")}
		s.Required = []string{"data"}
		s.Properties = map[string]*spec.RefOrSpec[spec.Schema]{"data": s.Properties["data"]}
	}
	return nil
}

func normalizeField(s *spec.Schema) {
	if s == nil {
		return
	}
	if s.Extensions["x-nullable"] == true && s.Type != nil {
		delete(s.Extensions, "x-nullable")
		*s.Type = append(*s.Type, "null")
	}
	if s.Format == "uint64" {
		// Swaggo 的 maximum 为 int，无法表示 uint64 的上界。
		s.WithExt("maximum", uint64(math.MaxUint64))
	}
}

func prepareOperation(op *spec.Operation, method string, admin bool, c *spec.Components) {
	// Swaggo 通过 map 展开结构体查询参数，排序以保证生成结果稳定。
	slices.SortFunc(op.Parameters, func(a, b *spec.RefOrSpec[spec.Extendable[spec.Parameter]]) int {
		return cmp.Compare(a.Spec.Spec.Name, b.Spec.Spec.Name)
	})
	for _, p := range op.Parameters {
		param := p.Spec.Spec
		normalizeField(param.Schema.Spec)
		if s := param.Schema.Spec; s != nil && s.Description == param.Description {
			s.Description = ""
		}
	}
	if op.RequestBody != nil {
		media := op.RequestBody.Spec.Spec.Content[jsonType]
		if media != nil && media.Spec.Schema != nil && media.Spec.Schema.Ref != nil && media.Spec.Schema.Ref.Ref == "#/components/schemas/model.AccountDemand" {
			write := schemaRef("AccountDemandWrite")
			if method == "POST" {
				create := spec.NewSchemaSpec()
				create.Spec.AllOf = []*spec.RefOrSpec[spec.Schema]{write}
				create.Spec.Required = []string{"order_no", "code", "type"}
				media.Spec.Schema = create
				media.Spec.Example = map[string]any{"order_no": "DEMO-001", "code": "001", "type": 2, "money": 1200}
			} else {
				media.Spec.Schema = write
				media.Spec.Example = map[string]any{"remark": "核对完成", "retry_count": 0}
			}
		}
	}
	responses := op.Responses.Spec.Response
	if admin {
		for _, code := range []string{"401", "500", "503"} {
			if responses[code] == nil {
				responses[code] = spec.NewResponseSpec()
			}
		}
	}
	for code, r := range responses {
		if r.Ref != nil {
			continue
		}
		if admin && c.Responses["Error"+code] != nil && len(r.Spec.Spec.Content) == 0 {
			responses[code] = spec.NewResponseRef(spec.NewRef("#/components/responses/Error" + code))
			continue
		}
		// Swaggo 的文件响应沿用 Swagger 2.0 类型，转换为 OpenAPI 二进制格式。
		for _, media := range r.Spec.Spec.Content {
			schema := media.Spec.Schema
			if schema != nil && schema.Spec != nil && schema.Spec.Type != nil && slices.Equal(*schema.Spec.Type, []string{"file"}) {
				media.Spec.Schema = swag.PrimitiveSchemaV3("string")
				media.Spec.Schema.Spec.Format = "binary"
			}
		}
		h := headers(admin)
		maps.Copy(h, r.Spec.Spec.Headers)
		r.Spec.Spec.Headers = h
	}
}

func header(description, example string) *spec.RefOrSpec[spec.Extendable[spec.Header]] {
	h := spec.NewHeaderSpec()
	h.Spec.Spec.Description = description
	h.Spec.Spec.Schema = swag.PrimitiveSchemaV3("string")
	h.Spec.Spec.Example = example
	return h
}

func headers(admin bool) map[string]*spec.RefOrSpec[spec.Extendable[spec.Header]] {
	h := map[string]*spec.RefOrSpec[spec.Extendable[spec.Header]]{
		"X-Request-ID": spec.NewHeaderRef(spec.NewRef("#/components/headers/RequestID")),
		"X-Trace-ID":   spec.NewHeaderRef(spec.NewRef("#/components/headers/TraceID")),
	}
	if admin {
		h["Cache-Control"] = spec.NewHeaderRef(spec.NewRef("#/components/headers/NoStore"))
	}
	return h
}
