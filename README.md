# adv-api

基于 Go 标准库 HTTP 服务的分层单体 API，使用 `go-yaml` 解析配置。当前提供代理管理、统一出站 HTTP 客户端、结构化日志、OpenTelemetry 链路追踪及优雅关闭。代理数据保存在内存中。

## 启动与环境

使用与 `go.mod` 匹配的 Go 工具链，在项目根目录选择一条命令启动。环境选择优先级为 `-env` > `ADV_ENV` > `dev`。

```bash
go run .                   # 默认 dev
go run . -env test         # 测试环境
ADV_ENV=prod go run .      # 生产环境，也可以用 -env prod
```

| 环境 | `config.yaml` 中的配置项 | 监听地址 | 最低日志级别和格式 | 日志目录 |
| --- | --- | --- | --- | --- |
| `dev` | `environments.dev` | `127.0.0.1:8080` | DEBUG 文本 | `logs/dev` |
| `test` | `environments.test` | `127.0.0.1:18080` | INFO JSON | `logs/test` |
| `prod` | `environments.prod` | `127.0.0.1:8080` | INFO JSON | `logs/prod` |

启动时只读取当前工作目录的 `config.yaml`。顶层字段为共用配置，`environments` 下各环境只需填写差异项。省略某个环境的配置段时，该环境沿用顶层值。默认文件不存在时使用内置默认值。未知环境、未知配置项、重复键和无效配置都会阻止启动。

管理接口默认关闭。可用 `openssl rand -hex 32` 生成令牌，在启动前通过环境变量 `ADV_ADMIN_TOKEN` 注入。不同环境应使用独立令牌，顶层配置中的值会被所有环境继承。若在私有 YAML 文件中设置 `auth.admin_token`，请使用引号将令牌写成字符串。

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
| `-addr` | `127.0.0.1:8080` | HTTP 监听地址 |
| `-proxies` | 空 | 初始代理列表，英文逗号分隔 |
| `-proxy-failures` | `3` | 连续失败阈值 |
| `-proxy-cooldown` | `30s` | 冷却时间 |
| `-request-timeout` | `15s` | 出站请求总超时 |
| `-shutdown-timeout` | `10s` | 优雅关闭等待时间 |
| `-log-level` / `log.level` | `info` | 最低日志级别，可选 `debug`、`info`、`warn`、`error` |
| `-log-format` / `log.format` | `json` | 标准错误和文件的输出格式，可选 `json`、`text` |
| `-log-dir` / `log.dir` | `logs` | 日志目录，相对路径从工作目录解析，设为空字符串可关闭文件输出 |
| `-trace-enabled` / `trace.enabled` | `true` | 开启请求追踪和上下文传播 |
| `trace.service_name` | `adv-api` | 上报的服务名 |
| `-trace-endpoint` / `trace.endpoint` | 空 | OTLP/HTTP 完整上报地址，留空时不导出 |
| `-trace-sample-ratio` / `trace.sample_ratio` | `1` | 新链路的采样比例，范围为 0 到 1 |
| `auth.admin_token` / 环境变量 `ADV_ADMIN_TOKEN` | 空 | 管理接口 Bearer 令牌；非空环境变量覆盖文件值，最终为空时管理接口返回 503 |

代理通过配置文件、参数或管理接口传入，不读取 `PROXY_URLS`。不要将包含实际令牌或代理密码的配置提交到公开仓库。对外部署时由反向代理终止 TLS，管理令牌通过 HTTPS 传递。

## 日志

日志包含 `env` 环境名，同时输出到标准错误和所选日志目录下的 `adv-api-YYYY-MM-DD.log`，每条一行。启动时自动创建目录和当天的文件，同一天重启会追加写入。按服务器本地日期切换文件，历史文件由部署环境管理，服务不会自动删除。

启用文件输出时，启动阶段无法打开文件会报错退出。运行中写入失败时，标准错误仍有完整日志，服务会在下次写入时重试。每次连续失败只报告一次文件写入错误。

```bash
# 本地调试，只在终端查看文本日志
go run . -log-level debug -log-format text -log-dir ''
```

访问日志记录请求方法、路径、状态码和耗时，JSON 中的 `duration` 单位为纳秒。4xx 使用 WARN，5xx 使用 ERROR，其他状态使用 INFO。响应头 `X-Request-ID` 与日志的 `request_id` 一致。访问日志省略查询参数、请求体和鉴权头，异常恢复日志省略 panic 的原始值。

业务代码可从请求上下文获取带有相同请求 ID 的日志器。进程级日志可直接使用标准库 `log/slog`。自定义字段需自行排除令牌、代理密码等敏感信息。

```go
// 在 HTTP handler 中使用 adv/internal/logging
items := proxies.List(r.Context())
logging.FromContext(r.Context()).Debug("代理列表查询完成", "count", len(items))
```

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

`/api/v1` 和 `/api/v2` 同时可用。两个版本目前共用管理令牌、代理池和响应格式，在任一版本增删代理都会立即影响另一个版本。健康检查 `GET /healthz` 独立于版本。

| 操作 | 方法 | v1 | v2 |
| --- | --- | --- | --- |
| 列出代理 | GET | `/api/v1/proxies` | `/api/v2/proxies` |
| 添加代理 | POST | `/api/v1/proxies` | `/api/v2/proxies` |
| 删除代理 | DELETE | `/api/v1/proxies/{id}` | `/api/v2/proxies/{id}` |

```bash
# 调用接口时使用与配置中相同的令牌，此变量不会自动从文件读取
export ADV_ADMIN_TOKEN='与服务所用的管理令牌相同的值'
API_BASE=http://127.0.0.1:8080/api/v2

# 存活检查，不需要令牌，也不检查代理健康
curl http://127.0.0.1:8080/healthz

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

成功响应使用 `{"code":"ok","data":...}`，添加、删除成功只返回 `code`。业务错误使用 `{"code":"invalid_proxy","message":"代理 URL 无效"}` 等结构。管理接口通过鉴权后，未匹配的路径和不支持的方法分别使用标准库的 404 和 405 响应。

ID 在单次进程生命周期内稳定，删除后不复用；重启后重新分配。增删操作即时影响后续选择，已发出的请求不被删除操作取消。列表隐藏用户名和密码。`available` 表示当前允许选用，并不表示主动探测确认健康。服务重启后，动态添加的代理不会保留。

## 目录和依赖方向

```text
main.go                    解析配置、处理进程信号
internal/
  app/                     组装依赖、管理 HTTP 服务生命周期
  config/
    config.go              配置定义、默认值与加载顺序
    flags.go               命令行参数和显式覆盖
    file.go                YAML 文件选择、解析和错误脱敏
    validate.go            环境和通用配置校验
    trace.go               追踪配置与校验
  router/
    router.go              公开路由、管理接口分组、挂载中间件
    v1.go                  v1 管理接口的方法、路径和处理函数
    v2.go                  v2 管理接口的方法、路径和处理函数
  handler/
    system.go              健康检查、公开路径的 404 响应
    proxy.go               代理接口的参数校验和服务调用
  middleware/
    http.go                请求 ID、入口追踪、访问日志、异常恢复
    admin.go               管理接口 Bearer 令牌鉴权
  response/                handler 和中间件共用的 JSON 响应
  logging/                 日志级别、格式、按天写入和请求上下文
  tracing/                 OpenTelemetry 采样与 OTLP/HTTP 导出
  service/                 业务操作，不依赖 HTTP handler
  outbound/                共享 HTTP 客户端和代理健康反馈
pkg/
  proxypool/               通用并发安全代理池
```

`app.New` 组装依赖，`router.New` 创建路由。所有请求先经过 `middleware.HTTP`。公开的 `GET /healthz` 直接进入健康检查，`/api/` 下的请求先经过 `middleware.RequireAdmin`，再匹配具体版本和业务接口。处理函数按 `handler → service → outbound / proxypool` 的方向调用。

保留根目录入口以支持 `go run .`，出现第二个可执行程序时再迁移至 `cmd/server`、`cmd/worker`。

## 增加业务

1. 在 `internal/service` 新增业务服务，通过构造函数注入依赖。HTTP 请求组件可依赖小接口 `Do(*http.Request) (*http.Response, error)`，方便测试替换。
2. 在 `internal/handler` 按业务模块添加处理函数，校验参数并使用 `response.OK` 或 `response.Error` 返回结果。
3. 新模块在 `router.Handlers` 增加对应字段，由 `app.New` 构造并注入。需要出站请求时，把共享客户端传给业务服务，使用 `http.NewRequestWithContext` 传递取消信号，读取后关闭响应体。
4. 在对应版本的路由文件注册完整的方法和路径。例如仅向 v2 添加接口时，在 `internal/router/v2.go` 的 `registerV2` 中注册。公开接口单独注册到 `root`。
5. 在 `internal/router` 补充路由测试，覆盖正常请求、缺少令牌和参数错误。

### 新增路由版本

以 v3 为例，在 `internal/router/v3.go` 定义 `registerV3(api *http.ServeMux, h Handlers)`，注册需要开放的 `/api/v3/...` 路径。在 `router.New` 中紧接 `registerV2(api, handlers)` 调用 `registerV3(api, handlers)`，沿用现有鉴权和追踪。兼容接口可复用处理函数，参数或响应格式有变化时为新版本单独实现处理函数，保留旧版本的行为。

确有持久化需求时再增加 `internal/repository`，接口定义在使用方。长任务确定需要异步执行后再设计任务模型和队列。

目前没有任务执行接口、数据库或公开 URL 转发接口。后续按真实业务添加；任务私有代理应使用独立池，避免混入共享代理池。

## 出站请求和关闭行为

出站客户端按请求轮询代理，底层 transport 自动按代理复用连接。收到 407 或明确的 `proxyconnect` 错误时记录失败，普通目标 HTTP 响应重置失败状态。取消、目标 TLS 错误和无法明确归因的网络错误不计为代理失败。该策略不会捕获所有代理故障；需要更精细的 CONNECT/SOCKS 故障归因时，在 outbound 中扩展。没有应用层自动重试，标准库对可重放请求保留自身的连接恢复行为。

收到 SIGINT/SIGTERM 后停止接受新连接，等待进行中的请求完成。超时后取消请求上下文并关闭连接。清理出站空闲连接后，服务会再等待最多 `server.shutdown_timeout` 刷新追踪数据，最后关闭日志文件。

## 验证

```bash
go test -race . ./internal/... ./pkg/...
go vet . ./internal/... ./pkg/...
go build -o /tmp/adv-api .
```

HTTP 接口测试使用内存 recorder，出站测试使用 `net.Pipe`，不依赖外部代理或网络监听端口。`adv/facebook` 和 `adv/tiktok` 中的每个示例都有独立的 `main` 函数，可使用 `go test adv/facebook/report.go` 等命令逐文件检查编译。
