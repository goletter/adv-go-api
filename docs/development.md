# 开发指南

[文档首页](README.md) · [接口约定](api.md) · [配置参考](configuration.md)

## 代码导航

| 需要修改的内容 | 从这里开始 |
| --- | --- |
| 启动顺序、进程信号、退出状态 | [main.go](../main.go) |
| HTTP 监听、超时和优雅关闭 | [配置和默认值](../internal/config/server.go) · [启动和关闭](../internal/bootstrap/server.go) |
| 增加共享服务 | [Services 和初始化顺序](../internal/bootstrap/bootstrap.go) · [数据库初始化和清理示例](../internal/bootstrap/database.go) |
| 定时任务 | [配置示例](configuration.md#定时任务) · [调度器](../pkg/scheduler/scheduler.go) · [任务执行](../internal/bootstrap/scheduler.go) |
| 注册接口、组装业务依赖 | [v1 路由](../internal/router/v1.go) · [依赖组装](../internal/bootstrap/router.go) |
| 账户需求增删改查 | [请求校验](../internal/request/account_demand.go) · [请求处理](../internal/handler/account_demand.go) · [业务规则](../internal/service/account_demand.go) · [数据库操作](../internal/repository/account_demand.go) |
| 广告报表列表与导出 | [请求参数](../internal/request/account_adv_report.go) · [接口](../internal/handler/account_adv_report.go) · [业务服务](../internal/service/account_adv_report.go) · [查询](../internal/repository/account_adv_report.go) |
| 账户报表参数与返回值 | [参数校验](../internal/request/account_insight.go) · [请求处理](../internal/handler/account_insight.go) · [响应格式](../internal/response/json.go) |
| Excel 导入导出 | [用法与限制](../pkg/excel/README.md) · [实现](../pkg/excel/excel.go) |
| 通用分页与报表查询 | [分页参数](../pkg/pagination/query.go) · [分页查询](../pkg/pagination/pagination.go) · [报表服务](../internal/service/account_insight.go) · [GORM 查询](../internal/repository/account_insight.go) |
| 鉴权、日志、追踪和异常处理 | [管理令牌](../internal/middleware/admin.go) · [请求流程](../internal/middleware/http.go) · [访问日志](../internal/middleware/access.go) · [异常日志](../internal/logging/recovery.go) · [追踪初始化](../internal/bootstrap/tracing.go) · [请求追踪](../internal/middleware/trace.go) |

## 启动顺序

`main.go` 中的 `run` 依次执行 `config.Load`、`services.Setup`、`services.SetupRouter` 和 `services.RunHTTP`。成功绑定 HTTP 端口后才启动已启用的定时任务。启动失败或服务退出时，`services.Close` 按逆序释放资源。

初始化顺序为日志、MySQL、Redis 和缓存、RabbitMQ、代理池、追踪器、出站客户端。日志通过 `slog.SetDefault` 对整个进程生效，同时只允许一组服务运行。即使 `Setup` 返回错误，调用方也要执行 `Close`，以释放先前已创建的资源并恢复原来的日志。

## 使用共享服务

`bootstrap.Services` 统一管理数据库连接、Redis 客户端、缓存、代理池、出站 HTTP 客户端和追踪器。在 [SetupRouter](../internal/bootstrap/router.go) 中通过构造函数传入各模块需要的依赖，例如 `repository.NewAccountInsight(s.db)` 和 `service.NewProxyService(s.proxyPool)`。新增出站请求时，可将 `s.httpClient` 传给相应的业务服务，复用同一个代理池。

### 编写定时任务

需要定期向队列发送 JSON 时，直接配置 [publish 任务](configuration.md#定时任务)。独立 Go 程序也可以用 `adv/pkg/scheduler` 执行自定义函数。例如每天北京时间 08:00 打印计划执行时间。

```go
func runDaily(ctx context.Context) error {
    plan, err := scheduler.Parse("0 8 * * *", "Asia/Shanghai")
    if err != nil {
        return err
    }
    plan.Run(ctx, func(ctx context.Context, at time.Time) {
        slog.InfoContext(ctx, "执行日报任务", "scheduled_at", at)
    })
    return nil
}
```

`Run` 在当前 goroutine 串行调用回调，取消 `ctx` 后退出。独立使用时需要自行处理回调错误和 panic。API 的 [任务执行代码](../internal/bootstrap/scheduler.go) 还负责多实例去重和退出清理。

### 使用 RabbitMQ

连接由 `Services` 统一管理。按需注入 `s.queue`，通过 [Publish 和 Consume](../pkg/queue/README.md) 投递和消费消息。未启用时操作返回 `queue.ErrDisabled`。

设置测试服务的 `ADV_RABBITMQ_*` 连接参数后，执行以下命令。测试会创建随机命名的持久化队列，验证发布确认、失败重投和消费确认，最后删除测试队列并关闭连接。

```sh
ADV_RABBITMQ_TEST=1 go test -count=1 -run TestRabbitMQRoundTrip ./internal/bootstrap
```

### 使用缓存

在 `SetupRouter` 中将 `s.cache` 传给需要缓存的服务。它复用 Redis 连接池，键前缀为 `adv:<运行环境>:cache:`。独立使用 [pkg/cache](../pkg/cache/cache.go) 时可通过 `cache.New(client, "example:")` 自定义前缀，客户端由创建方关闭。

```go
func example(ctx context.Context, c cache.Cache) error {
    const key = "account:42:name"
    if err := c.Set(ctx, key, "示例账户", 5*time.Minute); err != nil {
        return err
    }
    var name string
    hit, err := c.Get(ctx, key, &name)
    if err != nil {
        return err
    }
    if hit {
        fmt.Println(name)
    }
    return c.Delete(ctx, key)
}
```

`Get` 将 JSON 解码到非空指针。键不存在时返回 `false, nil`，读取或解码失败会返回错误。只判断键是否存在可用 `Exists`。过期时间为零表示不设过期时间，负数返回 `cache.ErrInvalidTTL`。关闭 Redis 时，缓存读取始终未命中，写入和删除跳过执行。

[`Remember`](../pkg/cache/remember.go) 命中时直接填充目标变量，不刷新过期时间。未命中时由回调填充同一个变量，回调成功后写入缓存。

```go
var name string
err := c.Remember(ctx, "account:42:name", 5*time.Minute, &name, func(ctx context.Context) error {
    var err error
    name, err = loadAccountName(ctx, 42)
    return err
})
```

关闭缓存时每次执行回调。读取失败时直接返回错误，写入失败时返回错误并保留已加载的值。同一个键并发未命中时，多个请求可能分别执行回调。

[列表操作](../pkg/cache/list.go)使用独立的 Redis 列表键。可调用 `n, err := c.RPush(ctx, "jobs", job1, job2)` 按顺序追加一个或多个元素，`n` 为追加后的列表长度。声明 `var jobs []Job` 后，调用 `err = c.LRange(ctx, "jobs", 0, -1, &jobs)` 读取全部元素。起止索引均包含在范围内，负索引从末尾计算。键不存在或缓存关闭时读取结果为空切片，解码失败时原切片保持不变。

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
    redis.go                初始化 Redis 客户端和共享缓存
    rabbitmq.go             初始化和关闭 RabbitMQ 连接
    scheduler.go            运行定时任务、通过 Redis 协调多个实例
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
pkg/queue/                  RabbitMQ 消息投递和消费
pkg/scheduler/              按时区和 Cron 表达式执行回调
pkg/cache/                  Redis JSON 缓存
pkg/excel/                  Excel 表格导入导出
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

在 [operations.go](../cmd/openapi/operations.go) 按处理器名登记接口说明，例如 `AccountAdvReport.List`。路径和方法取自实际注册结果。处理器里无需写 Swaggo 注解。新增处理器缺少说明、说明对应的路由已删除或操作 ID 重复时，生成命令会报错。

- `params` 保存参数说明。列表和导出可以共享筛选参数。带参数的接口默认声明 400，额外业务错误用 `failures` 指定。
- `data` 填写成功响应的数据类型。省略时，报表的 `List` 按同名模型生成分页和游标响应，`Export` 自动生成 Excel 下载响应，其他方法默认返回 `response.Empty`。
- 生成器统一补充响应头、管理接口的 Bearer 鉴权和 401、500、503 响应。

在项目根目录执行 `go generate .` 或 `go run ./cmd/openapi` 核对路由并生成文档，提交 [openapi.yaml](openapi.yaml) 后可[导入 Apifox](README.md#导入-apifox)。项目在 `go.mod` 固定 Swaggo v2 候选版以生成 OpenAPI 3.1。涉及调用方式变化时，同步更新[接口说明](api.md)。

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
