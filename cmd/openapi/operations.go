package main

import (
	"fmt"
	"go/ast"
	"maps"
	"net/http"
	"path"
	"reflect"
	"runtime"
	"slices"
	"strings"

	"github.com/swaggo/swag/v2"
)

// 只维护路由签名无法表达的说明、参数和返回类型。键使用处理器名，路径由路由表提供。
type operation struct {
	id, tag, summary, description string
	params                        []string
	data                          []string
	failures                      string
}

const demandID = `id path int true "账户需求记录 ID。" minimum(1) example(42) Format(uint64)`

var advFilters = []string{
	`code query string false "账户编号，保留前导零。" maxLength(100) example(001)`,
	`campaign_id query string false "广告系列 ID。" maxLength(100)`,
	`start_at query string false "开始日期下界，包含当天。" Format(date) example(2026-01-01)`,
	`end_at query string false "结束日期上界，包含当天。" Format(date) example(2026-01-31)`,
}

var operations = map[string]operation{
	"Health":       {id: "getHealth", tag: "系统", summary: "检查 HTTP 服务", description: "不查询数据库，不检查代理端点。", data: []string{"handler.HealthStatus"}},
	"Proxy.List":   {id: "listProxies", tag: "代理管理", summary: "列出当前进程的代理和冷却状态", data: []string{"[]proxypool.Status"}},
	"Proxy.Add":    {id: "addProxy", tag: "代理管理", summary: "添加代理", description: "请求体最大 16 KiB。重复添加同一地址时保留原有 ID 和健康状态。", params: []string{`body body request.ProxyInput true "代理地址"`}},
	"Proxy.Remove": {id: "removeProxy", tag: "代理管理", summary: "按 ID 删除当前进程中的代理", params: []string{`id path int true "从当前进程的代理列表获取，重启后需重新查询。" minimum(1) example(1) Format(uint64)`}, failures: "400,404"},
	"AccountDemand.List": {
		id: "listAccountDemands", tag: "账户需求", summary: "账户需求分页列表", description: "按 ID 倒序，支持组合精确筛选。字符串为空时忽略，参数不能重复。",
		params: []string{`page query int false "页码" minimum(1) default(1)`, `page_size query int false "每页条数" minimum(1) maximum(100) default(20)`, `filter query model.AccountDemandFilter false "精确筛选"`},
		data:   []string{"service.AccountDemandPage"},
	},
	"AccountDemand.Detail": {id: "getAccountDemand", tag: "账户需求", summary: "按 ID 查看账户需求详情", params: []string{demandID}, data: []string{"model.AccountDemand"}, failures: "400,404"},
	"AccountDemand.Create": {
		id: "createAccountDemand", tag: "账户需求", summary: "新增账户需求", description: "写入需求表，接口本身不调用广告平台。请求体最大 16 KiB。",
		params: []string{`body body model.AccountDemand true "新增需求，必须提供 order_no、code 和 type。"`}, data: []string{"model.AccountDemand"}, failures: "400,409",
	},
	"AccountDemand.Update": {
		id: "updateAccountDemand", tag: "账户需求", summary: "修改账户需求",
		params: []string{demandID, `body body model.AccountDemand true "至少传一项，未传字段保持原值，最大 16 KiB。"`}, data: []string{"model.AccountDemand"}, failures: "400,404,409",
	},
	"AccountDemand.Delete":  {id: "deleteAccountDemand", tag: "账户需求", summary: "按 ID 永久删除一条账户需求", params: []string{demandID}, failures: "400,404"},
	"AccountInsight.Detail": {id: "getAccountInsight", tag: "账户报表", summary: "查询单条账户报表详情", params: []string{`id path int true "账户报表列表返回的记录 ID。" minimum(1) example(100) Format(uint64)`}, data: []string{"model.AccountInsight"}, failures: "400,404"},
	"AccountInsight.List": {
		id: "listAccountInsights", tag: "账户报表", summary: "按记录 ID 倒序查询账户报表", description: "默认按页码返回对象。仅使用 limit 或 before_id 进行分页时返回数组。\npage 与 limit 同传时仍返回对象。每个参数最多出现一次，不接受未知参数。",
		params: []string{
			`code query string false "保留前导零，省略或为空时查询所有账户。" maxLength(100) example(001)`,
			`page query int false "页码模式从第 1 页开始。不能与 before_id 同传。" minimum(1)`,
			`page_size query int false "页码模式每页条数，默认 20。不能与 limit 或 before_id 同传。" minimum(1) maximum(100)`,
			`before_id query int false "游标上界，不包含该记录。0 表示从最新记录开始，不能与 page 或 page_size 同传。" minimum(0) Format(uint64)`,
			`limit query int false "游标模式每次返回的最大条数，默认 20。与 page 同传时作为每页条数。" minimum(1) maximum(100)`,
		},
	},
	"AccountInsight.Export": {id: "exportAccountInsights", tag: "账户报表", summary: "导出账户报表 Excel", description: "按记录 ID 倒序导出全部匹配记录，空结果仅包含表头。仅支持 code 参数。", params: []string{`code query string false "账户编号，保留前导零。省略或为空时导出所有账户。" maxLength(100) example(001)`}},
	"AccountAdvReport.List": {
		id: "listAccountAdvReports", tag: "广告报表", summary: "按记录 ID 倒序查询广告报表", description: "默认按页码返回分页对象，仅用 limit 或 before_id 翻页时返回数组。每个参数最多出现一次。",
		params: slices.Concat(advFilters, []string{
			`page query int false "页码，默认 1。" minimum(1)`,
			`page_size query int false "每页条数，默认 20。" minimum(1) maximum(100)`,
			`before_id query int false "不包含该记录，不能与 page 或 page_size 同传。" minimum(0) Format(uint64)`,
			`limit query int false "游标模式条数，与 page 同传时作为每页条数，不能与 page_size 同传。" minimum(1) maximum(100)`,
		}),
	},
	"AccountAdvReport.Export": {id: "exportAccountAdvReports", tag: "广告报表", summary: "导出广告报表 Excel", description: "按记录 ID 倒序导出全部匹配记录，空结果仅包含表头。不接受分页参数。", params: advFilters},
}

// Swaggo 用同一套解析器处理内存里的接口说明和项目中的真实 Go 类型。
func parseOperations(parser *swag.Parser, routes map[string]http.HandlerFunc) error {
	file := &ast.File{Name: ast.NewIdent("openapi")}
	for _, pkg := range []string{"internal/handler", "internal/model", "internal/service", "internal/request", "internal/response", "pkg/proxypool"} {
		file.Imports = append(file.Imports, &ast.ImportSpec{Path: &ast.BasicLit{Value: fmt.Sprintf("%q", "adv/"+pkg)}})
	}
	seen := make(map[string]bool)
	for _, pattern := range slices.Sorted(maps.Keys(routes)) {
		fn := routes[pattern]
		method, route, _ := strings.Cut(pattern, " ")
		name := handlerName(fn)
		op, ok := operations[name]
		if !ok {
			return fmt.Errorf("%s 缺少处理器 %s 的接口说明", pattern, name)
		}
		seen[name] = true
		file.Decls = []ast.Decl{&ast.FuncDecl{Doc: op.comments(name, method, route)}}
		if err := parser.ParseRouterAPIInfoV3(&swag.AstFileInfo{Path: name, File: file, ParseFlag: swag.ParseOperations}); err != nil {
			return err
		}
	}
	for name := range operations {
		if !seen[name] {
			return fmt.Errorf("处理器 %s 已有接口说明但未注册路由", name)
		}
	}
	return nil
}

// 将绑定的方法名 (*AccountDemand).List-fm 和普通函数名 Health 转成说明表的键。
func handlerName(fn http.HandlerFunc) string {
	full := runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
	name := strings.TrimPrefix(path.Base(full), "handler.")
	name = strings.TrimSuffix(name, "-fm")
	return strings.Replace(strings.TrimPrefix(name, "(*"), ").", ".", 1)
}

func (op operation) comments(name, method, route string) *ast.CommentGroup {
	if method == "PATCH" && strings.HasPrefix(op.id, "update") {
		op.id = "patch" + strings.TrimPrefix(op.id, "update")
	}
	doc := new(ast.CommentGroup)
	add := func(line string) { doc.List = append(doc.List, &ast.Comment{Text: "// @" + line}) }
	add("Summary " + op.summary)
	add("ID " + op.id)
	add("Tags " + op.tag)
	for line := range strings.Lines(op.description) {
		add("Description " + strings.TrimSuffix(line, "\n"))
	}
	for _, param := range op.params {
		add("Param " + param)
	}
	if strings.HasSuffix(name, ".Export") {
		add("Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		add(`Success 200 {file} file "` + op.tag + ` XLSX 文件"`)
		add(`Header 200 {string} Content-Disposition "attachment; filename=` + path.Base(path.Dir(route)) + `.xlsx"`)
	} else {
		if len(op.data) == 0 && strings.HasSuffix(name, ".List") {
			model := strings.TrimSuffix(name, ".List")
			op.data = []string{"service." + model + "Page", "[]model." + model}
		}
		if len(op.data) == 0 {
			add("Success 200 {object} response.Empty")
		}
		for _, typ := range op.data {
			add("Success 200 {object} response.Body[" + typ + "]")
		}
	}
	if op.failures == "" && len(op.params) > 0 {
		op.failures = "400"
	}
	if op.failures != "" {
		add("Failure " + op.failures)
	}
	add("Router " + route + " [" + strings.ToLower(method) + "]")
	return doc
}
