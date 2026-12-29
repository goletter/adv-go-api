# adv-api

使用 Go 标准库 HTTP 服务和 GORM，提供账户报表查询与代理管理。报表来自 MySQL，代理保存在内存中。

## 代码导航

| 需要修改的内容 | 从这里开始 |
| --- | --- |
| 启动顺序、进程信号、退出状态 | [main.go](main.go) |
| HTTP 监听、超时和优雅关闭 | [配置和默认值](internal/config/server.go) · [启动和关闭](internal/bootstrap/server.go) |
| 增加共享服务 | [初始化顺序](internal/bootstrap/bootstrap.go) · [数据库初始化和清理示例](internal/bootstrap/database.go) · [共享实例](internal/global/global.go) |
| 注册接口、组装业务依赖 | [v1 路由](internal/router/v1.go) · [依赖组装](internal/bootstrap/router.go) |
| 账户报表参数与返回值 | [参数校验](internal/request/account_insight.go) · [请求处理](internal/handler/account_insight.go) · [响应格式](internal/response/json.go) |
| 报表分页与数据库查询 | [分页规则](internal/service/account_insight.go) · [数据模型](internal/model/account_insight.go) · [GORM 查询](internal/repository/account_insight.go) |
| 鉴权、日志、追踪和异常处理 | [管理令牌](internal/middleware/admin.go) · [请求流程](internal/middleware/http.go) · [访问日志](internal/middleware/access.go) · [链路追踪](internal/middleware/trace.go) |

## 启动与环境

在项目根目录执行 `go run .` 启动 HTTP 服务。环境选择优先级为 `-env` > `ADV_ENV` > `dev`。

```bash
go run .                   # 默认 dev
go run . -env test         # 测试环境
ADV_ENV=prod go run .      # 生产环境，也可以用 -env prod
go run . -mysql-enabled=false  # 本地临时跳过 MySQL
```

默认开发环境下，另开终端执行 `curl http://127.0.0.1:8080/healthz` 检查服务是否启动。按 `Ctrl+C` 可优雅关闭。

`main.go` 中的 `run` 依次执行 `config.Load`、`services.Setup`、`bootstrap.SetupRouter` 和 `bootstrap.RunHTTP`。每个组件初始化成功时登记清理动作。启动失败或服务退出时，`services.Close` 按逆序释放资源。

| 环境 | `config.yaml` 中的配置项 | 监听地址 | 最低日志级别和格式 | 日志目录 |
| --- | --- | --- | --- | --- |
| `dev` | `environments.dev` | `127.0.0.1:8080` | DEBUG 文本 | `logs/dev` |
| `test` | `environments.test` | `127.0.0.1:18080` | INFO JSON | `logs/test` |
| `prod` | `environments.prod` | `127.0.0.1:8080` | INFO JSON | `logs/prod` |

启动时只读取当前工作目录的 `config.yaml`。顶层字段为共用配置，`environments` 下各环境只需填写差异项。省略某个环境的配置段时，该环境沿用顶层值。默认文件不存在时使用内置默认值。未知环境、未知配置项、重复键和无效配置都会阻止启动。

管理接口默认关闭。可用 `openssl rand -hex 32` 生成令牌，在启动前通过环境变量 `ADV_ADMIN_TOKEN` 注入。不同环境应使用独立令牌，顶层配置中的值会被所有环境继承。若在私有 YAML 文件中设置 `auth.admin_token`，请使用引号将令牌写成字符串。

## 引用共享服务

业务包导入 `"adv/internal/global"` 后可按需引用以下实例。每个进程共享一组服务，由 `bootstrap` 统一初始化和关闭。业务代码在初始化完成后使用，不要在包级变量或 `init()` 中提前读取，也不要自行覆盖或关闭实例。

| 引用 | 用途 |
| --- | --- |
| `global.DB` | GORM 数据库连接，未启用 MySQL 时为 `nil` |
| `global.Logger` | 进程级 `slog` 日志，与 `slog.Default()` 共用实例 |
| `global.ProxyPool` | 管理接口和出站请求共用的代理池 |
| `global.HTTPClient` | 通过代理池发送请求的 HTTP 客户端 |
| `global.Tracer` | OpenTelemetry 追踪器，未启用时为 `nil` |

## YAML 配置

配置优先级从高到低为显式命令行参数、非空环境变量、环境配置、共用配置、内置默认值。`ADV_ADMIN_TOKEN` 覆盖管理令牌，`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` 覆盖追踪上报地址。修改文件后需要重启服务。环境配置中的 `proxy.urls` 会替换整个列表，`urls: []` 可清空列表。以下示例只为开发环境设置初始代理，可将 `proxy` 合并到已有的 `environments.dev` 下。

```yaml
environments:
  dev:
    proxy:
      urls:
        - "http://127.0.0.1:7890"
        - "socks5://127.0.0.1:1080"
      failure_threshold: 3
      cooldown: 30s
```

显式指定 `-config` 时，只读取指定的 YAML 文件，路径不存在会报错。`-config ''` 跳过所有文件。两种方式都保留环境名、环境变量和命令行参数。

```bash
go run . -env prod -config /path/to/config.yaml -addr 127.0.0.1:9090
```

可以将 `proxy.urls` 留空，启动后通过管理接口添加。没有可用代理时，出站客户端返回错误，不会自动直连。管理接口的动态增删不会写回文件。`-proxies` 覆盖整个文件代理列表，`-proxies ''` 清空初始列表。`-h` 查看全部参数。

| 配置 | 内置默认值 | 说明 |
| --- | --- | --- |
| `-env` / `ADV_ENV` | `dev` | 运行环境，可选 `dev`、`test`、`prod` |
| `-config` | `config.yaml` | 显式指定时仅加载该文件 |
| `-addr` / `server.address` | `127.0.0.1:8080` | HTTP 监听地址 |
| `server.read_header_timeout` | `5s` | 读取请求头的超时 |
| `server.read_timeout` | `10s` | 读取完整请求的超时，包含请求体 |
| `server.write_timeout` | `30s` | 写入响应的超时 |
| `server.idle_timeout` | `60s` | 长连接等待下一个请求的超时 |
| `server.max_header_bytes` | `1048576` | 请求头大小限制，单位为字节 |
| `-shutdown-timeout` / `server.shutdown_timeout` | `10s` | 优雅关闭等待时间 |
| `-proxies` | 空 | 初始代理列表，英文逗号分隔 |
| `-proxy-failures` | `3` | 连续失败阈值 |
| `-proxy-cooldown` | `30s` | 冷却时间 |
| `-request-timeout` | `15s` | 出站请求总超时 |
| `-log-level` / `log.level` | `info` | 最低日志级别，可选 `debug`、`info`、`warn`、`error` |
| `-log-format` / `log.format` | `json` | 标准错误和文件的输出格式，可选 `json`、`text` |
| `-log-dir` / `log.dir` | `logs` | 日志目录，相对路径从工作目录解析，设为空字符串可关闭文件输出 |
| `-trace-enabled` / `trace.enabled` | `true` | 开启请求追踪和上下文传播 |
| `trace.service_name` | `adv-api` | 上报的服务名 |
| `-trace-endpoint` / `trace.endpoint` | 空 | OTLP/HTTP 完整上报地址，留空时不导出 |
| `-trace-sample-ratio` / `trace.sample_ratio` | `1` | 新链路的采样比例，范围为 0 到 1 |
| `auth.admin_token` / 环境变量 `ADV_ADMIN_TOKEN` | 空 | 管理接口 Bearer 令牌；非空环境变量覆盖文件值，最终为空时管理接口返回 503 |

代理通过配置文件、参数或管理接口传入，不读取 `PROXY_URLS`。不要将包含实际令牌或代理密码的配置提交到公开仓库。对外部署时由反向代理终止 TLS，管理令牌通过 HTTPS 传递。

## MySQL

启用 `mysql.enabled` 时，服务会在监听 HTTP 请求前检查数据库连接。请确认地址、端口、用户名和库名与实际数据库一致，建议通过环境变量 `ADV_MYSQL_PASSWORD` 注入密码。连接失败时服务会报错退出。

要在开发环境连接本机已有的 `adv_dev` 数据库，将以下 `mysql` 配置合并到 `environments.dev`。其他环境继续使用顶层配置。

```yaml
environments:
  dev:
    mysql:
      enabled: true
      username: "adv"
      database: "adv_dev"
```

| 配置项 | 环境变量 | 内置默认值（不读取文件时） |
| --- | --- | --- |
| `mysql.enabled` | `ADV_MYSQL_ENABLED` | `false`，可用 `-mysql-enabled=true` 或 `-mysql-enabled=false` 覆盖 |
| `mysql.host` | `ADV_MYSQL_HOST` | `127.0.0.1` |
| `mysql.port` | `ADV_MYSQL_PORT` | `3306` |
| `mysql.username` | `ADV_MYSQL_USERNAME` | 空，启用时必填 |
| `mysql.password` | `ADV_MYSQL_PASSWORD` | 空，在私有 YAML 中填写时请使用引号 |
| `mysql.database` | `ADV_MYSQL_DATABASE` | 空，启用时必填 |

连接使用 `utf8mb4`，时间字段按进程本地时区解析。`mysql.tls` 默认为 `false`，设为 `true` 时启用 TLS 并校验服务端证书。`mysql.connect_timeout` 默认为 `5s`。连接池最多打开 20 个连接（`max_open_conns`），最多保留 5 个空闲连接（`max_idle_conns`），连接最长使用时间为 `3m`（`conn_max_lifetime`）。

应用退出时释放连接池。应用不会自动建库、建表或迁移数据，代理仍保存在内存中。

例如，可用 `global.DB.WithContext(ctx)` 查询当前库中的普通表。服务启动时不会执行这条查询。

```go
func listTables(ctx context.Context) ([]string, error) {
    if global.DB == nil {
        return nil, errors.New("MySQL 未启用")
    }
    var tables []string
    err := global.DB.WithContext(ctx).
        Table("information_schema.TABLES").
        Where("TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = ?", "BASE TABLE").
        Order("TABLE_NAME").
        Pluck("TABLE_NAME", &tables).Error
    return tables, err
}
```

## 日志

日志包含 `env` 环境名，同时输出到标准错误和所选日志目录下的 `adv-api-YYYY-MM-DD.log`，每条一行。启动时自动创建目录和当天的文件，同一天重启会追加写入。按服务器本地日期切换文件，历史文件由部署环境管理，服务不会自动删除。

启用文件输出时，启动阶段无法打开文件会报错退出。运行中写入失败时，标准错误仍有完整日志，服务会在下次写入时重试。每次连续失败只报告一次文件写入错误。

```bash
# 本地调试，只在终端查看文本日志
go run . -log-level debug -log-format text -log-dir ''
```

每个请求完成后，访问日志会在同一条记录中写入请求方法、路径、状态码、耗时、`input` 和 `output`。JSON 中的 `duration` 单位为纳秒。4xx 使用 WARN，5xx 使用 ERROR，其他状态使用 INFO。响应头 `X-Request-ID` 与日志的 `request_id` 一致。

| 日志字段 | 内容 |
| --- | --- |
| `input.query` | URL 查询参数，例如 `page`、`page_size` 和 `code`。没有查询参数时省略 |
| `input.body` | 处理器实际读取的 JSON 请求体。没有读取内容时为 `null` |
| `output` | 实际写出的 JSON 响应，包含成功结果或错误信息 |

访问日志不记录请求头和原始 panic 值。令牌、密码、密钥等敏感字段替换为 `[REDACTED]`，代理 URL 仅保留协议、主机和端口。请求体和响应体分别最多记录 64 KiB，超过时仅记录 `omitted` 标记和字节数。非 JSON 对象或数组、解析失败的内容、超长查询串和重复参数的值使用 `[OMITTED]`。这些限制仅作用于日志。

账户报表中的账户名称、编码和花费会写入访问日志，请限制日志目录和日志采集系统的访问权限。

进程级日志可直接使用 `global.Logger.Info("任务启动")`。处理 HTTP 请求时，用 `logging.FromContext(ctx)` 保留请求 ID 和追踪信息。自定义字段需自行排除令牌、代理密码等敏感信息。

```go
// 在 HTTP handler 中使用 adv/internal/logging
items := proxies.List(r.Context())
logging.FromContext(r.Context()).Debug("代理列表查询完成", "count", len(items))
```

## 异常捕获

请求触发 `panic` 时，按 `request_id` 或 `trace_id` 查找 `request panic` 错误日志。`panic.type` 记录异常类型，`panic.stack` 记录函数、文件名和行号，省略异常原文、函数参数和本机目录。

- 响应尚未发送时，接口返回 HTTP 500 和统一的 JSON 错误响应，消息为“服务内部错误”。
- 已发送响应时，服务中断本次响应，访问日志保留已发送的状态码并标记 `aborted=true`。
- 启动或 HTTP 监听发生异常时，服务释放资源并以状态码 1 退出。关闭某个组件时发生异常，其他组件仍会继续关闭。

Go 的 `recover` 只在当前 goroutine 生效。新建后台任务时，可在该 goroutine 内调用 `recovery.Run(global.Logger, "任务执行异常", task)`，其中 `task` 的类型为 `func() error`。调用方仍需处理返回的错误。

## 链路追踪

默认在本地生成追踪 ID 并关联日志。可用以下命令发起请求，在响应头中找到 `X-Trace-ID`，再按该值检索日志的 `trace_id` 字段。

```bash
curl -i http://127.0.0.1:8080/healthz
```

有效的 W3C `traceparent` 会延续上游链路和采样决定。缺失或无效时会创建新链路。请求日志和 `logging.FromContext(ctx)` 包含 `trace_id`、`span_id` 和原有的 `request_id`。未采样的请求仍有追踪 ID。`-trace-enabled=false` 可关闭追踪，保留请求 ID。

配置采集器后，服务通过 OTLP/HTTP 批量导出已采样的 span。以下命令假设本机已有采集器监听 4318 端口。

```bash
OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=http://127.0.0.1:4318/v1/traces go run . -env test
```

上报数据使用 `service.name` 和 `deployment.environment.name` 标识服务与环境。HTTP 服务端 span 使用路由模板，代理查询、添加和删除各有业务 span。共享出站客户端在收到响应头或请求失败时结束客户端 span，向下游传递 `traceparent` 和有效的 `tracestate`。业务层需要把请求上下文传给 `http.NewRequestWithContext` 才能延续当前链路。追踪属性省略请求体、查询参数、代理凭据、鉴权头和原始异常值。

## 接口

当前启用 `/api/v1`，所有管理接口均需 Bearer 令牌。健康检查 `GET /healthz` 独立于版本，无需令牌。

| 操作 | 方法 | 路径 |
| --- | --- | --- |
| 查询账户报表 | GET | `/api/v1/account-insights` |
| 列出代理 | GET | `/api/v1/proxies` |
| 添加代理 | POST | `/api/v1/proxies` |
| 删除代理 | DELETE | `/api/v1/proxies/{id}` |

```bash
# 调用接口时使用与配置中相同的令牌，此变量不会自动从文件读取
export ADV_ADMIN_TOKEN='与服务所用的管理令牌相同的值'
API_BASE=http://127.0.0.1:8080/api/v1

# 存活检查，不需要令牌，也不检查代理健康
curl http://127.0.0.1:8080/healthz

# 查询指定账户的第 1 页报表
curl -G "$API_BASE/account-insights" \
  -H "Authorization: Bearer $ADV_ADMIN_TOKEN" \
  --data-urlencode "code=示例账户编码" \
  --data-urlencode "page=1" --data-urlencode "page_size=20"

# 动态添加代理，重复添加幂等
curl -X POST "$API_BASE/proxies" \
  -H "Authorization: Bearer $ADV_ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"url":"http://127.0.0.1:8081"}'

# 查询 ID、脱敏地址、失败次数、可用状态和冷却截止时间
curl "$API_BASE/proxies" \
  -H "Authorization: Bearer $ADV_ADMIN_TOKEN"

# 使用查询结果中的 ID 删除
curl -X DELETE "$API_BASE/proxies/1" \
  -H "Authorization: Bearer $ADV_ADMIN_TOKEN"
```

所有 JSON 响应固定包含 `code`、`data`、`message`、`trace_id` 四个字段。顶层 `code` 为整数，与 HTTP 状态码一致。成功时 `code` 为 `200`，`message` 为空字符串。无返回数据或请求失败时 `data` 为 `null`。`trace_id` 与响应头 `X-Trace-ID` 一致，关闭追踪时为空字符串。

```json
{
  "code": 200,
  "data": {"status": "ok"},
  "message": "",
  "trace_id": "11112222333344445555666677778888"
}
```

管理接口通过鉴权后，未匹配的路径返回 404，不支持的方法返回 405。账户报表记录中的 `code` 仍为字符串，保留账户编码的前导零。

ID 在单次进程生命周期内稳定，删除后不复用；重启后重新分配。增删操作即时影响后续选择，已发出的请求不被删除操作取消。列表隐藏用户名和密码。`available` 表示当前允许选用，并不表示主动探测确认健康。服务重启后，动态添加的代理不会保留。

### 账户报表查询

`GET /api/v1/account-insights?page=2&page_size=20` 按记录 ID 倒序返回第 2 页报表。以下参数均可省略，每个参数最多传一次。

| 参数 | 说明 |
| --- | --- |
| `code` | 账户编码，最多 100 个字符。省略或留空时查询所有账户 |
| `page` | 页码，从 1 开始，默认 1 |
| `page_size` | 每页 1 到 100 条，默认 20 条 |

默认请求和仅传 `code` 的请求都返回分页对象。记录数组位于 `data.list`，每条记录包含 `id`、`name`、`code`、`spend`、`start_at` 和 `end_at`。金额以字符串返回，日期可为 `null`。`total` 和 `total_pages` 分别为筛选后的总条数和总页数。页码超出末页时保留总数，返回空数组。没有匹配记录时返回以下结构。

```json
{
  "code": 200,
  "data": {
    "list": [],
    "page": 1,
    "page_size": 20,
    "total": 0,
    "total_pages": 0
  },
  "message": "",
  "trace_id": "11112222333344445555666677778888"
}
```

旧版游标请求继续直接在 `data` 中返回数组，不统计总数。首页传 `limit=20`，下一页传 `limit=20&before_id=上一页最后一条记录的ID`，保持 `code` 不变。`before_id` 不能与 `page` 或 `page_size` 混用。传入 `page` 时，可用 `limit` 代替 `page_size`，两者不能同时传入。

无效参数返回 400，MySQL 未启用时返回 503，查询失败时返回 500。

## 目录和依赖方向

```text
main.go                     API 入口
internal/
  config/                   读取配置文件、环境变量、命令行参数并校验
  bootstrap/
    bootstrap.go            初始化顺序和逆序释放资源
    logger.go               日志初始化和清理
    database.go             数据库初始化和清理
    proxy.go                代理池和出站 HTTP 客户端
    tracing.go              链路追踪初始化和清理
    router.go               组装接口依赖
    server.go               启动 HTTP 监听和优雅关闭
  global/                   进程共用的服务实例

  router/                   公开路由和版本化管理接口
  middleware/               鉴权、请求 ID、日志、追踪和异常恢复
  request/                  解析和校验查询参数、路径参数及请求体
  handler/                  调用业务服务并选择 HTTP 状态码
  response/                 统一 JSON 响应

  service/                  业务规则、分页及所需的数据访问接口
  model/                    数据记录与查询条件
  repository/               GORM 查询

  database/                 MySQL 连接池和 GORM 初始化
  outbound/                 通过代理池发送 HTTP 请求
  logging/                  日志格式、按天写入和请求上下文
  tracing/                  OpenTelemetry 采样与导出
  recovery/                 捕获 panic 和记录调用栈
pkg/proxypool/              通用并发安全代理池
examples/                   Facebook、TikTok 独立示例
```

### 跟读一次账户报表请求

1. `middleware.HTTP` 创建请求 ID 并开始追踪。`/api/` 下的请求先经过 `RequireAdmin` 鉴权，再匹配 `router/v1.go` 的路由。
2. `handler.AccountInsight.List` 调用 `request.ParseAccountInsightQuery`，根据参数选择页码或游标模式。
3. `service.AccountInsightService` 决定是否统计总数，计算查询范围。它通过 `AccountInsightRepository` 接口调用数据层。
4. `repository.AccountInsight` 使用请求上下文执行 GORM 查询，返回 `model.AccountInsight` 记录。
5. 处理器通过 `response.OK` 或 `response.Error` 写出响应，中间件记录脱敏后的输入和输出。

### 新增业务接口

1. 在 `internal/service` 实现业务规则。涉及数据库时，在 `internal/model` 定义记录和查询条件，在 `internal/repository` 实现查询。只使用内存的功能可参考代理模块。
2. 在 `internal/request` 校验入参，在 `internal/handler` 调用业务服务并返回统一响应。
3. 在 `router.Handlers` 添加处理器字段，在 `internal/bootstrap/router.go` 组装依赖。为已有模块增加方法时通常可以复用现有处理器。
4. 在 `internal/router/v1.go` 注册管理接口。公开接口单独注册到 `router.New` 的 `root`。目前只启用 v1，`v2.go` 保留示例，启用时需在 `router.New` 显式调用 `registerV2`。
5. 补充正常请求、缺少令牌、参数错误和业务边界测试。可参考 [HTTP 中间件测试](internal/middleware/http_test.go) 构造请求和检查响应。

## 出站请求和关闭行为

出站客户端按请求轮询代理，底层 transport 自动按代理复用连接。收到 407 或明确的 `proxyconnect` 错误时记录失败，普通目标 HTTP 响应重置失败状态。取消、目标 TLS 错误和无法明确归因的网络错误不计为代理失败。该策略不会捕获所有代理故障；需要更精细的 CONNECT/SOCKS 故障归因时，在 outbound 中扩展。没有应用层自动重试，标准库对可重放请求保留自身的连接恢复行为。

收到 SIGINT/SIGTERM 后停止接受新连接，等待进行中的请求完成。超时后取消请求上下文并关闭连接。清理出站空闲连接后，服务会再等待最多 `server.shutdown_timeout` 刷新追踪数据，最后关闭数据库连接池和日志文件。

## 验证

```bash
go test -race ./...
go vet ./...
go build -o /tmp/adv-api .
```

接口和分页测试使用内存中的 HTTP 请求和模拟数据，无需启动 MySQL。每个示例都在独立目录下，可用 `go build ./examples/...` 一次检查全部示例的编译。
