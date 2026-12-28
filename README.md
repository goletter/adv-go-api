# adv-api

基于 Go 标准库 HTTP 服务的分层单体 API 服务，使用 `go-toml/v2` 解析配置。当前提供服务启动、配置校验、代理管理、统一出站 HTTP 客户端、结构化日志及优雅关闭。代理数据保存在内存中。

## 启动

使用与 `go.mod` 匹配的 Go 工具链，在项目根目录编辑 `config.toml`：

```toml
[server]
address = "127.0.0.1:8080"
shutdown_timeout = "10s"

[auth]
admin_token = "替换成你自己生成的令牌"

[proxy]
urls = ["http://127.0.0.1:7890", "socks5://127.0.0.1:1080"]
failure_threshold = 3
cooldown = "30s"

[outbound]
request_timeout = "15s"
```

可使用 `openssl rand -hex 32` 生成令牌，将输出填入 `auth.admin_token`。项目自带配置中令牌和代理列表为空，填好后启动：

```bash
go run .

# 指定其他配置文件，或覆盖文件中的部分配置
go run . -config /path/to/config.toml -addr 127.0.0.1:9090
```

优先级为：显式命令行参数 > 非空环境变量 `ADV_ADMIN_TOKEN`（仅令牌）> 配置文件 > 内置默认值。配置文件只在启动时读取，修改后需要重启；管理接口的动态增删不会写回文件。未知字段、格式错误和无效配置会阻止启动。

默认从当前工作目录读取 `config.toml`，默认文件不存在时使用内置默认值。显式指定 `-config` 的文件不存在时会报错；`-config ''` 可关闭文件读取。

可以将 `proxy.urls` 留空，启动后通过管理接口添加。没有可用代理时，出站客户端返回错误，不会自动直连。`-proxies` 覆盖整个文件代理列表，`-proxies ''` 清空初始列表。`-h` 查看全部参数。

| 配置 | 默认值 | 说明 |
| --- | --- | --- |
| `-config` | `config.toml` | TOML 配置文件路径 |
| `-addr` | `127.0.0.1:8080` | HTTP 监听地址 |
| `-proxies` | 空 | 初始代理列表，英文逗号分隔 |
| `-proxy-failures` | `3` | 连续失败阈值 |
| `-proxy-cooldown` | `30s` | 冷却时间 |
| `-request-timeout` | `15s` | 出站请求总超时 |
| `-shutdown-timeout` | `10s` | 优雅关闭等待时间 |
| `auth.admin_token` / 环境变量 `ADV_ADMIN_TOKEN` | 空 | 管理接口 Bearer 令牌；非空环境变量覆盖文件值，最终为空时管理接口返回 503 |

代理通过配置文件、参数或管理接口传入，不读取 `PROXY_URLS`。不要将包含实际令牌或代理密码的配置提交到公开仓库。对外部署时由反向代理终止 TLS，管理令牌通过 HTTPS 传递。

## 接口

```bash
# 调用接口时使用与配置中相同的令牌，此变量不会自动从文件读取
export ADV_ADMIN_TOKEN='与 config.toml 中 auth.admin_token 相同的值'

# 存活检查，不需要令牌，也不检查代理健康
curl http://127.0.0.1:8080/healthz

# 动态添加代理，重复添加幂等
curl -X POST http://127.0.0.1:8080/api/v1/proxies \
  -H "Authorization: Bearer $ADV_ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"url":"http://127.0.0.1:8081"}'

# 查询 ID、脱敏地址、失败次数、可用状态和冷却截止时间
curl http://127.0.0.1:8080/api/v1/proxies \
  -H "Authorization: Bearer $ADV_ADMIN_TOKEN"

# 使用查询结果中的 ID 删除
curl -X DELETE http://127.0.0.1:8080/api/v1/proxies/1 \
  -H "Authorization: Bearer $ADV_ADMIN_TOKEN"
```

成功响应使用 `{"code":"ok","data":...}`；添加、删除成功只返回 `code`。业务错误使用 `{"code":"invalid_proxy","message":"代理 URL 无效"}` 等结构。路由器自身的 405 响应使用标准库默认格式。

ID 在单次进程生命周期内稳定，删除后不复用；重启后重新分配。增删操作即时影响后续选择，已发出的请求不被删除操作取消。列表隐藏用户名和密码。`available` 表示当前允许选用，并不表示主动探测确认健康。服务重启后，动态添加的代理不会保留。

## 目录和依赖方向

```text
main.go                    解析配置、处理进程信号
internal/
  app/                     组装依赖、管理 HTTP 服务生命周期
  config/                  配置加载和校验
  handler/                 HTTP 参数、鉴权和响应
  middleware/              请求 ID、访问日志、异常恢复
  service/                 业务操作，不依赖 HTTP handler
  outbound/                共享 HTTP 客户端和代理健康反馈
pkg/
  proxypool/               通用并发安全代理池
```

调用方向：`handler → service → outbound / proxypool`。`app` 是依赖组装入口，底层包不依赖上层。保留根目录入口以支持 `go run .`；出现第二个可执行程序时再迁移至 `cmd/server`、`cmd/worker`。

## 增加业务

1. 在 `internal/service` 新增业务服务，通过构造函数注入依赖。HTTP 请求组件可依赖小接口 `Do(*http.Request) (*http.Response, error)`，方便测试替换。
2. 在 `app.New` 中把共享出站客户端传给业务服务，不在 handler 中临时创建代理池或客户端。
3. 在 `internal/handler` 添加参数校验和响应，再注册路由。业务请求使用 `http.NewRequestWithContext` 传递取消信号；读取后关闭响应体。
4. 确有持久化需求时再增加 `internal/repository`，接口定义在使用方。长任务确定需要异步执行后再设计任务模型和队列。

目前没有任务执行接口、数据库或公开 URL 转发接口。后续按真实业务添加；任务私有代理应使用独立池，避免混入共享代理池。

## 出站请求和关闭行为

出站客户端按请求轮询代理，底层 transport 自动按代理复用连接。收到 407 或明确的 `proxyconnect` 错误时记录失败，普通目标 HTTP 响应重置失败状态。取消、目标 TLS 错误和无法明确归因的网络错误不计为代理失败。该策略不会捕获所有代理故障；需要更精细的 CONNECT/SOCKS 故障归因时，在 outbound 中扩展。没有应用层自动重试，标准库对可重放请求保留自身的连接恢复行为。

收到 SIGINT/SIGTERM 后停止接受新连接，等待进行中的请求完成；超时后取消请求上下文并关闭连接，最后清理出站空闲连接。日志包含请求 ID、路径、状态码和耗时，不记录请求体、查询参数或鉴权头。

## 验证

```bash
go test -race ./...
go vet ./...
go build -o /tmp/adv-api .
```

HTTP 接口测试使用内存 recorder，出站测试使用 `net.Pipe`，不依赖外部代理或网络监听端口。
