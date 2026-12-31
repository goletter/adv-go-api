# 运行与排障

[文档首页](README.md) · [Docker 部署](../deploy/docker/README.md) · [配置参考](configuration.md)

## 快速定位

先请求健康接口，再用相同的主机和端口检查目标接口。记录 HTTP 状态、响应中的 `message`、`X-Request-ID` 和 `X-Trace-ID`。健康检查只覆盖 HTTP 服务，不能证明数据库可查询或代理可连接。

```sh
curl -i http://127.0.0.1:8080/healthz
# 使用 Compose 时，从项目根目录查看容器状态和最近日志
docker compose -f deploy/docker/docker-compose.yaml ps
docker compose -f deploy/docker/docker-compose.yaml logs --tail=100 api api-next gateway
```

| 现象 | 排查步骤 |
| --- | --- |
| 启动时出现“加载配置失败” | 检查工作目录、`-config` 路径和提示的 YAML 行列。用 `-config=` 跳过文件时，环境变量仍然生效 |
| “启动 HTTP 服务失败” | 查看端口是否被占用。本机可传 `-addr=127.0.0.1:9090`，Compose 使用 `ADV_PORT` 调整宿主机端口 |
| “连接 MySQL 失败” | 从服务所在网络核对地址和端口，检查库名、权限、TLS 与超时。容器内的 `127.0.0.1` 指向容器自身 |
| 健康检查成功，管理接口返回 503 | `尚未配置管理令牌` 需要设置 `ADV_ADMIN_TOKEN` 后重启。账户需求或报表返回 `MySQL 未启用` 时，检查 `ADV_MYSQL_ENABLED` |
| 账户需求返回 409 或 500 | 409 时按 `order_no` 核对已有记录。500 时检查 `account_demands` 表结构、[读写权限](configuration.md#mysql)和数据库连接 |
| 401 或 404 | 核对 Bearer 请求头、路径和版本。管理接口先鉴权，当前仅启用 v1。删除代理前请重新列出当前进程的代理 ID |
| Excel 导出提示 `socket hang up` | 按请求 ID 检查 `aborted`、`duration_ms`、`response_body_bytes` 和“报表下载中断”日志。响应头中的 200 无法证明文件完整，需对比 `Content-Length` 和实际下载字节数。导出在工作簿生成后才发送响应头，检查客户端和反向代理的等待时限是否覆盖生成时间 |
| 报表返回 400、404 或 500 | 400 检查[分页参数组合](api.md#账户报表)或详情 ID。详情 404 时确认使用的是[报表记录 ID](api.md#账户报表详情)。500 检查对应的 `account_insights` 或 `account_adv_reports` 表、列、读取权限与数据库连通性 |
| 列表有代理，但请求没有可用代理 | 看 `available` 和 `cooldown_until`。全部冷却时等待冷却结束或添加其他可用代理。重启后动态修改会丢失 |
| 有追踪 ID，采集器看不到数据 | 先检查是否配置 OTLP 端点，再确认网络、采样比例和上游采样决定。只有已采样的 span 会导出 |

## 日志

默认终端和文件都使用 JSON Lines，每行一个完整的 JSON 对象。请求的 `input` 和响应的 `output` 保留嵌套结构，可以直接读取 `input.query.code` 或 `output.data.id`。`-log-format text` 只切换终端格式。

启用文件日志时，服务按服务器本地日期写入 `adv-api-YYYY-MM-DD.jsonl`。当天重启会继续追加，跨天自动切换文件。旧版 `.log` 文件保持原样，不会被追加或自动转换。

在项目根目录查看开发环境最近 10 条记录，或用 `jq` 只筛选错误请求。

```sh
file="logs/dev/adv-api-$(date +%F).jsonl"
tail -n 10 "$file" | python3 -m json.tool --json-lines
jq 'select(.msg == "http request" and .status >= 400) | {time, client_ip, user_agent_original, route, path, status, duration_ms, trace_id, input, output}' "$file"
```

从 Docker 提取 API 日志时，去掉 Compose 的容器名前缀，并将标准错误合并到管道中。

```sh
docker compose -f deploy/docker/docker-compose.yaml logs --no-color --no-log-prefix api api-next 2>&1 | jq -R 'fromjson?'
```

启用文件输出时，启动阶段无法打开文件会报错退出。运行中写入失败时，标准错误仍有完整日志，服务会在下次写入时重试。每次连续失败只报告一次文件写入错误。

```bash
# 本地调试，只在终端查看文本日志
go run main.go -config= -mysql-enabled=false -log-level debug -log-format text -log-dir=
```

达到配置的最低日志级别时，每次请求写入一条 `msg="http request"` 的访问日志。4xx 使用 WARN，5xx 和中断的请求使用 ERROR，其他状态使用 INFO。响应头 `X-Request-ID` 与日志的 `request_id` 一致。

| 日志字段 | 内容 |
| --- | --- |
| `client_ip`、`peer_ip` | 客户端 IP 和连接到 API 的对端 IP，均不带端口。默认两者一致，反向代理场景见[可信代理配置](configuration.md#可信代理) |
| `user_agent_original` | 原始 User-Agent，未提供时为空字符串 |
| `scheme`、`host`、`http_version` | 请求协议、主机名（可能带端口）和 API 收到的 HTTP 版本 |
| `referer_origin` | 来源页仅保留协议、主机和端口，未提供时为空字符串 |
| `method`、`path`、`route`、`status` | 请求方法、实际路径、匹配的路由模板和 HTTP 状态码。例如详情请求可按 `/api/v1/account-insights/{id}` 汇总 |
| `duration_ms`、`duration` | 同一次请求的耗时，分别以毫秒和纳秒记录 |
| `request_body_bytes`、`response_body_bytes` | 应用实际读取的请求体和写入的响应体字节数，不含请求头和响应头。鉴权提前返回时，未读的请求体计为 0 |
| `input.query` | URL 查询参数，例如 `page`、`page_size` 和 `code`。没有查询参数时省略 |
| `input.body` | 处理器实际读取的 JSON 请求体。没有读取内容时为 `null` |
| `output` | 实际写出的 JSON 响应，包含成功结果或错误信息 |

访问日志不保存完整请求头、Authorization、Cookie、原始转发头或原始 panic 值。User-Agent、Host、Referer 各限 4 KiB，超长值和无法提取 HTTP(S) 站点的 Referer 记为 `[OMITTED]`。

查询参数和 JSON 中的令牌、密码、密钥等敏感字段替换为 `[REDACTED]`，代理 URL 仅保留协议、主机和端口。请求体和响应体分别最多记录 64 KiB，超过时仅记录 `omitted` 标记和字节数。非 JSON 对象或数组、解析失败的内容、超长查询串和重复参数的值使用 `[OMITTED]`。这些限制仅作用于日志。

日志包含客户端 IP、User-Agent、账户需求单号、备注和报表数据，请限制日志目录和采集系统的访问权限，按需设置保留期限。

进程级日志可直接使用 `slog.Info("任务启动")`。处理 HTTP 请求时，用 `logging.FromContext(ctx)` 保留请求 ID、客户端 IP、User-Agent 和追踪信息。自定义字段需自行排除令牌、代理密码等敏感信息。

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

Go 的 `recover` 只在当前 goroutine 生效。新建后台任务时，可在该 goroutine 内调用 `logging.RunWithRecovery(slog.Default(), "任务执行异常", task)`，其中 `task` 的类型为 `func() error`。调用方仍需处理返回的错误。

## 链路追踪

默认在本地生成追踪 ID 并关联日志。可用以下命令发起请求，在响应头中找到 `X-Trace-ID`，再按该值检索日志的 `trace_id` 字段。

```bash
curl -i http://127.0.0.1:8080/healthz
```

有效的 W3C `traceparent` 会延续上游链路和采样决定。缺失或无效时会创建新链路。请求日志和 `logging.FromContext(ctx)` 包含 `trace_id`、`span_id` 和原有的 `request_id`。未采样的请求仍有追踪 ID。`-trace-enabled=false` 可关闭追踪，保留请求 ID。

配置采集器后，服务通过 OTLP/HTTP 批量导出已采样的 span。以下命令假设本机已有采集器监听 4318 端口。

```bash
OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=http://127.0.0.1:4318/v1/traces go run main.go -env test -config= -mysql-enabled=false -log-dir=
```

上报数据使用 `service.name` 和 `deployment.environment.name` 标识服务与环境。HTTP 服务端 span 使用路由模板，代理查询、添加和删除各有业务 span。共享出站客户端在收到响应头或请求失败时结束客户端 span，向下游传递 `traceparent` 和有效的 `tracestate`。业务层需要把请求上下文传给 `http.NewRequestWithContext` 才能延续当前链路。追踪属性省略请求体、查询参数、代理凭据、鉴权头和原始异常值。

## 出站请求和关闭行为

[出站客户端](../internal/bootstrap/outbound.go)按请求轮询代理，底层 transport 自动按代理复用连接。收到 407 或明确的 `proxyconnect` 错误时记录失败，普通目标 HTTP 响应重置失败状态。取消、目标 TLS 错误和无法明确归因的网络错误不计为代理失败。要识别更多 CONNECT/SOCKS 代理故障，可扩展 `proxyTransport.RoundTrip` 的错误判断。没有应用层自动重试，标准库对可重放请求保留自身的连接恢复行为。

收到 SIGINT/SIGTERM 后停止接受新连接，取消定时任务上下文，等待进行中的 HTTP 请求完成。超时后取消请求上下文并关闭连接。服务随后等待定时任务退出，清理出站空闲连接、刷新追踪数据，并关闭 RabbitMQ、Redis、数据库连接池和日志文件。

HTTP 关闭、等待定时任务退出和追踪刷新的超时上限各为 `server.shutdown_timeout`，默认 10 秒。Compose 为 API 进程留出 40 秒。调高超时时请相应增大 `stop_grace_period`。

Docker 更新时从项目根目录运行 `./deploy/docker/deploy.sh`。网关保持运行，新 API 通过健康检查后接收流量，旧 API 随后退出。部署失败时先检查入口和两个 API 的日志，再按[平滑重启说明](../deploy/docker/README.md#启动与平滑重启)确认当前后端。进程内的动态代理记录不会随切换保留。
