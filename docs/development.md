# 开发指南

[文档首页](README.md) · [接口约定](api.md) · [配置参考](configuration.md)

## 代码导航

| 需要修改的内容 | 从这里开始 |
| --- | --- |
| 启动顺序、进程信号、退出状态 | [main.go](../main.go) |
| HTTP 监听、超时和优雅关闭 | [配置和默认值](../internal/config/server.go) · [启动和关闭](../internal/bootstrap/server.go) |
| 增加共享服务 | [Services 和初始化顺序](../internal/bootstrap/bootstrap.go) · [数据库初始化和清理示例](../internal/bootstrap/database.go) |
| 注册接口、组装业务依赖 | [v1 路由](../internal/router/v1.go) · [依赖组装](../internal/bootstrap/router.go) |
| 账户需求增删改查 | [请求校验](../internal/request/account_demand.go) · [请求处理](../internal/handler/account_demand.go) · [业务规则](../internal/service/account_demand.go) · [数据库操作](../internal/repository/account_demand.go) |
| 账户报表参数与返回值 | [参数校验](../internal/request/account_insight.go) · [请求处理](../internal/handler/account_insight.go) · [响应格式](../internal/response/json.go) |
| 通用分页与报表查询 | [分页参数](../pkg/pagination/query.go) · [分页查询](../pkg/pagination/pagination.go) · [报表服务](../internal/service/account_insight.go) · [GORM 查询](../internal/repository/account_insight.go) |
| 鉴权、日志、追踪和异常处理 | [管理令牌](../internal/middleware/admin.go) · [请求流程](../internal/middleware/http.go) · [访问日志](../internal/middleware/access.go) · [异常日志](../internal/logging/recovery.go) · [追踪初始化](../internal/bootstrap/tracing.go) · [请求追踪](../internal/middleware/trace.go) |

## 启动顺序

`main.go` 中的 `run` 依次执行 `config.Load`、`services.Setup`、`services.SetupRouter` 和 `bootstrap.RunHTTP`。需要关闭的组件在初始化成功时登记清理动作。启动失败或服务退出时，`services.Close` 按逆序释放资源。

初始化顺序为日志、MySQL、代理池、追踪器、出站客户端。日志通过 `slog.SetDefault` 对整个进程生效，同时只允许一组服务运行。即使 `Setup` 返回错误，调用方也要执行 `Close`，以释放先前已创建的资源并恢复原来的日志。

## 使用共享服务

`bootstrap.Services` 统一管理数据库连接、代理池、出站 HTTP 客户端和追踪器。在 [SetupRouter](../internal/bootstrap/router.go) 中通过构造函数传入各模块需要的依赖，例如 `repository.NewAccountInsight(s.db)` 和 `service.NewProxyService(s.proxyPool)`。新增出站请求时，可将 `s.httpClient` 传给相应的业务服务，复用同一个代理池。

## 目录和依赖方向

```text
main.go                     API 入口
cmd/openapi/                用 Swaggo 生成 OpenAPI JSON 和 YAML，核对路由
docs/                       接口、配置、开发与运维文档
deploy/docker/              镜像构建、Compose 部署和环境变量示例
internal/
  config/                   读取配置文件、环境变量、命令行参数并校验
  bootstrap/
    bootstrap.go            共享服务及其初始化和清理顺序
    logger.go               日志初始化和清理
    database.go             初始化 MySQL 连接池和 GORM，关闭连接池
    proxy.go                初始化代理池
    outbound.go             出站 HTTP 客户端和代理请求处理
    tracing.go              OpenTelemetry 采样、导出和关闭
    router.go               组装接口依赖
    server.go               启动 HTTP 监听和优雅关闭

  router/                   公开路由和版本化管理接口
  middleware/               鉴权、请求 ID、日志、追踪和异常恢复
  request/                  解析和校验查询参数、路径参数及请求体
  handler/                  调用业务服务并选择 HTTP 状态码
  response/                 统一 JSON 响应

  service/                  业务规则及所需的数据访问接口
  model/                    数据记录与查询条件
  repository/               GORM 查询

  logging/                  日志格式、按天写入和请求上下文
    recovery.go             捕获 panic 和记录调用栈
pkg/pagination/             页码参数、分页查询和返回结构
pkg/proxypool/              通用并发安全代理池
examples/                   Facebook、TikTok 独立示例
```

### 复用分页

账户需求和账户报表共用 [pkg/pagination](../pkg/pagination/pagination.go)。新列表接口可以参照[账户需求服务](../internal/service/account_demand.go)接入。

1. 请求层用 `pagination.Parse(values)` 读取 `page` 和 `page_size`，将结果赋给 `q.Params`。其余参数由业务代码校验并写入 `q.Filter`。默认第 1 页，每页 20 条，最多 100 条。
2. 数据层实现 `pagination.Source[T, F]`。其中 `T` 是记录类型，`F` 是筛选条件类型。`Count(ctx, filter)` 和 `List(ctx, filter, offset, limit)` 应使用相同的筛选条件，列表还需要稳定的排序。
3. 服务层接收 `pagination.Query[F]`，调用 `pagination.Fetch(ctx, s.repo, q)` 返回 `pagination.Page[T]`。分页包处理偏移量、总页数和空页。无匹配记录或超出末页时只执行统计查询，`list` 返回空数组。

### 账户报表列表与详情

1. `middleware.HTTP` 创建请求 ID 并开始追踪。`/api/` 下的请求先经过 `RequireAdmin` 鉴权，再匹配 `router/v1.go` 的路由。
2. `handler.AccountInsight.List` 调用 `request.ParseAccountInsightQuery`，根据参数选择页码或游标模式。
3. 报表通过 `pagination.ParseWithLimit` 兼容旧参数。页码模式调用 `pagination.Fetch`。使用 `before_id` 或单独使用 `limit` 时，服务直接按游标查列表，跳过统计并返回数组。
4. `repository.AccountInsight` 使用请求上下文执行 GORM 查询，返回 `model.AccountInsight` 记录。
5. 处理器通过 `response.OK` 或 `response.Error` 写出响应，中间件记录脱敏后的输入和输出。

详情请求由 `handler.AccountInsight.Detail` 读取路径中的 `id`，通过 `AccountInsightService.Detail` 调用 `FindByID`，只查一条记录。未命中时业务层返回 `ErrAccountInsightNotFound`，处理器将其映射为 HTTP 404。

### 新增业务接口

1. 在 `internal/service` 实现业务规则。涉及数据库时，在 `internal/model` 定义记录和查询条件，在 `internal/repository` 实现查询。只使用内存的功能可参考代理模块。
2. 在 `internal/request` 校验入参，在 `internal/handler` 调用业务服务并返回统一响应。
3. 在 `router.Handlers` 添加处理器字段，在 `internal/bootstrap/router.go` 组装依赖。为已有模块增加方法时通常可以复用现有处理器。
4. 在 `internal/router/v1.go` 注册管理接口。公开接口注册到 [registerRoutes](../internal/router/router.go) 的 `root`。目前只启用 v1，`v2.go` 保留示例，启用时需在 `registerRoutes` 显式调用 `registerV2`。
5. 用 `net/http/httptest` 构造请求，检查正常请求、缺少令牌、参数错误和业务边界的响应。

参考[代理接口](../internal/handler/proxy.go)编写 Swaggo 注释。用 `@Param` 声明入参，`@Success` 引用 `response.Body[类型]` 或 `response.Empty`，`@Failure 400,404` 可合并业务错误码。生成器统一补充响应头，以及管理接口的 Bearer 鉴权和 401、500、503 响应。

执行 `go run ./cmd/openapi` 核对路由并生成文档，提交 [openapi.yaml](openapi.yaml) 后可[导入 Apifox](README.md#导入-apifox)。项目在 `go.mod` 固定 Swaggo v2 候选版以生成 OpenAPI 3.1。涉及调用方式变化时，同步更新[接口说明](api.md)。

## 数据库查询示例

从 [SetupRouter](../internal/bootstrap/router.go) 传入连接，查询时使用请求上下文。下面的函数可在开发时列出当前数据库的普通表。服务启动时只检查连接，不运行这条查询。

```go
func listTables(ctx context.Context, db *gorm.DB) ([]string, error) {
    if db == nil {
        return nil, errors.New("MySQL 未启用")
    }
    var tables []string
    err := db.WithContext(ctx).
        Table("information_schema.TABLES").
        Where("TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = ?", "BASE TABLE").
        Order("TABLE_NAME").
        Pluck("TABLE_NAME", &tables).Error
    return tables, err
}
```

## 验证

在项目根目录执行以下命令。显式指定 `main.go` 可以单独编译 API 入口，避免根目录里的临时程序参与构建。

```sh
go build -o /tmp/adv-api main.go
go test -race ./cmd/... ./internal/... ./pkg/...
go vet main.go
go vet ./cmd/... ./internal/... ./pkg/...
```

上述构建和测试无需 MySQL。接口验证步骤见[本地联调](README.md#本地联调)。连接[独立测试库](configuration.md#mysql)后，可从报表列表中取一条记录的 `id` 调用[详情接口](api.md#账户报表详情)，核对详情的 `data` 与该列表项是否一致。

联调[账户需求](api.md#账户需求)时，使用唯一测试单号创建记录，保存响应中的 `data.id`。重复创建应返回 409。按单号和 `status=0` 查询后，用 PATCH 写入零值和空备注，再读取详情核对未传字段。最后只删除本次创建的测试记录，再次查询或删除应返回 404。

## 独立示例

[Facebook](../examples/facebook/) 和 [TikTok](../examples/tiktok/) 目录中的每个 Go 文件都有自己的 `main` 函数。按文件编译，避免同一包内出现多个入口。下列命令只检查编译，不会执行示例中的网络请求。

```sh
for example in examples/facebook/*.go examples/tiktok/*.go; do
  go build -o /dev/null "$example" || break
done
```
