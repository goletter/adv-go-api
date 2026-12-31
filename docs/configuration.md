# 配置参考

[文档首页](README.md) · [Docker 部署](../deploy/docker/README.md) · [运行与排障](operations.md)

## 配置加载

先按 `-env`、`ADV_ENV`、`dev` 的顺序确定环境，可选 `dev`、`test`、`prod`。然后按以下优先级取值，从高到低排列。

1. 显式传入的命令行参数，包括 `false`、`0` 和空字符串。
2. 非空环境变量。空值不会清除文件里的令牌或密码。
3. YAML 中所选环境的 `environments.<环境>` 配置。
4. YAML 顶层共用配置。
5. [程序内置默认值](../internal/config/config.go)。

未传 `-config` 时从当前工作目录读取 `config.yaml`，缺失时沿用内置默认值。显式指定路径时只读取该文件，文件不存在会报错。`-config=` 跳过文件，环境变量仍生效。配置在启动时加载，修改后需要重启。

| 启动方式 | 配置来源 | 默认监听和日志 |
| --- | --- | --- |
| `go run main.go -config=` | 内置默认值和环境变量 | `127.0.0.1:8080`，INFO JSON，`logs` |
| `go run main.go -env dev` | 仓库配置的 dev 段及共用配置 | `127.0.0.1:8080`，DEBUG JSON，`logs/dev` |
| `go run main.go -env test` | 仓库配置的 test 段及共用配置 | `127.0.0.1:18080`，INFO JSON，`logs/test` |
| `ADV_ENV=prod go run main.go` | 仓库配置的 prod 段及共用配置 | `127.0.0.1:8080`，INFO JSON，`logs/prod` |
| [Docker Compose](../deploy/docker/docker-compose.yaml) | 内置配置、容器环境变量及镜像启动参数 | 容器内 `0.0.0.0:8080`，宿主机 `127.0.0.1:8080`，只写标准错误 |

仓库配置启用了 MySQL，使用前请检查连接目标和鉴权设置。仅测试本地接口可按[本地联调](README.md#本地联调)跳过仓库配置。Compose 默认不挂载该文件，`ADV_PORT` 和 `ADV_BIND_IP` 只影响端口发布。

## YAML 配置

下面是独立的 `config.local.yaml` 示例。顶层字段由所有环境继承。所选环境可覆盖单个字段，`proxy.urls` 会整组替换，`[]` 可清空。加载器只接受一个 YAML 文档，未知字段、重复键和未知环境名都会导致启动失败。

```yaml
server:
  address: "127.0.0.1:8080"
mysql:
  enabled: false
log:
  dir: ""
proxy:
  urls: []
environments:
  dev:
    log:
      level: debug
  test:
    server:
      address: "127.0.0.1:18080"
    proxy:
      urls:
        - "http://127.0.0.1:7890"
        - "socks5://127.0.0.1:1080"
```

```sh
go run main.go -h
go run main.go -env test -config config.local.yaml
```

以下各表列出**内置默认值**。时长使用带单位的字符串，例如 `500ms`、`5s`、`3m`。管理令牌、密码和含凭据的代理地址请通过运行环境或私有文件提供。YAML 中的字符串凭据建议加引号，避免被解析为数字或布尔值。

## HTTP 与鉴权

| YAML 字段 | 参数或环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `server.address` | `-addr` | `127.0.0.1:8080` | 端口为 1 到 65535 |
| `server.trusted_proxy_hops` | `-trusted-proxy-hops` | `0` | 访问日志信任的反向代理跳数，不能为负数，见[可信代理](#可信代理) |
| `server.read_header_timeout` | — | `5s` | 读取请求头 |
| `server.read_timeout` | — | `10s` | 读取完整请求，包含请求体 |
| `server.write_timeout` | — | `30s` | 普通请求的响应写入时限。广告报表和账户报表的 Excel 导出使用单独的 6 分钟写入时限，查询和逐行处理限时 5 分钟 |
| `server.idle_timeout` | — | `60s` | 等待同一连接的下一个请求 |
| `server.max_header_bytes` | — | `1048576` | 请求头上限，单位为字节 |
| `server.shutdown_timeout` | `-shutdown-timeout` | `10s` | HTTP 关闭、等待定时任务退出和追踪刷新各自的超时上限 |
| `auth.admin_token` | `ADV_ADMIN_TOKEN` | 空 | 不允许空格、制表符或换行，留空时管理接口返回 503 |

超时和请求头上限均须大于零。每个环境建议使用独立令牌，可用 `openssl rand -hex 32` 生成。对外部署时通过 HTTPS 反向代理传递管理令牌。

### 可信代理

默认忽略转发头，`client_ip` 取自直接连接。只有 API 无法被客户端绕过代理直接访问，且所有入口都经过固定数量的可信代理时，才将 `server.trusted_proxy_hops` 设为对应跳数。代理需正确维护 [X-Forwarded-For](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/X-Forwarded-For#trusted_proxy_count) 和 X-Forwarded-Proto。

例如配置为 `1` 时，日志从 X-Forwarded-For 最右侧取一个 IP。配置为 `2` 时，取倒数第二个 IP。所需地址缺失或格式无效时，回退到直连 IP 和连接协议。地址有效时，单个值为 `http` 或 `https` 的 X-Forwarded-Proto 可覆盖日志的 `scheme`。此设置只影响日志，不参与鉴权。

## RabbitMQ

启用后，API 启动时建立 AMQP 0-9-1 连接。连接、认证或虚拟主机授权失败时启动失败。客户端启用心跳和自动恢复，运行期间断开后默认最多重试 5 次。服务退出时关闭共享连接。现有 HTTP 接口和 `/healthz` 不依赖队列，也不会自动声明业务队列。

| YAML | 参数或环境变量 | 内置默认值 |
| --- | --- | --- |
| `rabbitmq.enabled` | `-rabbitmq-enabled` / `ADV_RABBITMQ_ENABLED` | `false` |
| `rabbitmq.host` | `ADV_RABBITMQ_HOST` | `127.0.0.1` |
| `rabbitmq.port` | `ADV_RABBITMQ_PORT` | `5672` |
| `rabbitmq.username` | `ADV_RABBITMQ_USERNAME` | `adv` |
| `rabbitmq.password` | `ADV_RABBITMQ_PASSWORD` | 空，启用时必填 |
| `rabbitmq.vhost` | `ADV_RABBITMQ_VHOST` | `/` |
| `rabbitmq.tls` | `ADV_RABBITMQ_TLS` | `false` |
| `rabbitmq.connect_timeout` | `ADV_RABBITMQ_CONNECT_TIMEOUT` | `5s` |

虚拟主机填原始名称，无需 URL 编码。启用 TLS 时按服务端实际监听端口设置 `port`，通常为 `5671`。客户端使用系统信任库校验证书。用户名和密码建议通过环境变量提供。

在本机已有 RabbitMQ 且已设置 `ADV_RABBITMQ_USERNAME` 和 `ADV_RABBITMQ_PASSWORD` 时，可以跳过仓库配置单独验证连接。

```sh
go run main.go -config= -rabbitmq-enabled -log-dir=
```

## 定时任务

定时任务随 API 启动，默认关闭。下面的命令跳过仓库配置，使用内置的 `heartbeat` 任务。终端每 10 秒输出一次「定时任务执行完成」，包含任务名和计划执行时间。按 `Ctrl+C` 退出。

```sh
go run main.go -config= -scheduler-enabled -log-dir=
```

| YAML | 参数或环境变量 | 内置默认值 |
| --- | --- | --- |
| `scheduler.enabled` | `-scheduler-enabled` / `ADV_SCHEDULER_ENABLED` | `false` |
| `scheduler.timezone` | `ADV_SCHEDULER_TIMEZONE` | `Asia/Shanghai` |
| `scheduler.jobs` | `ADV_SCHEDULER_JOBS`，用 JSON 数组整体替换列表 | 每 10 秒执行一次日志任务 |

在 `config.yaml` 中修改 `scheduler` 后重启。每个任务的 `name` 必须唯一。`cron` 按「分 时 日 月 周」填写，也可以在最前面加「秒」。请给表达式加引号。

```yaml
scheduler:
  enabled: true
  timezone: Asia/Shanghai
  jobs:
    - name: heartbeat
      type: log
      cron: "*/10 * * * * *"
    - name: daily-report
      type: publish
      cron: "0 8 * * *"
      queue: account.report.test
      payload:
        code: "001"
        type: export
```

只需要日志时保留第一个任务即可。第二个任务要求同时启用 [RabbitMQ](#rabbitmq)。它每天北京时间 08:00 向 `account.report.test` 投递一条 `{"code":"001","type":"export"}` 消息。报表导出逻辑需由[消费者](../pkg/queue/README.md)实现。日志不会输出消息正文。

同一实例内，不同任务可以并发执行。同一任务运行期间会跳过后续触发时间，停机期间的任务也不会补跑。每次执行的上下文超时为 30 秒，失败时记录错误，等待下一次计划时间。

多实例部署时请共用同一个 Redis 数据库和 `ADV_ENV`。每个计划时间只有取得 Redis 执行权的实例尝试运行，去重键保留 1 小时。Redis 报错时跳过本次执行。实例取得执行权后退出或投递失败，本次任务可能丢失。未启用 Redis 时，每个实例独立执行，建议只在一个实例上开启定时任务。

## Redis

本地默认关闭。可用 `go run main.go -config= -redis-enabled` 连接本机 Redis。启用后启动时执行一次 `PING`，连接或认证失败会终止启动。服务退出时关闭连接池。`/healthz` 不检查 Redis，代理池仍保存在进程内。

| YAML | 参数 / 环境变量 | 内置默认值 |
| --- | --- | --- |
| `redis.enabled` | `-redis-enabled` / `ADV_REDIS_ENABLED` | `false` |
| `redis.host` | `ADV_REDIS_HOST` | `127.0.0.1` |
| `redis.port` | `ADV_REDIS_PORT` | `6379` |
| `redis.username` | `ADV_REDIS_USERNAME` | 空 |
| `redis.password` | `ADV_REDIS_PASSWORD` | 空 |
| `redis.db` | `ADV_REDIS_DB` | `0` |
| `redis.tls` | — | `false` |
| `redis.connect_timeout` | — | `5s` |

## MySQL

| YAML 字段 | 参数或环境变量 | 默认值 |
| --- | --- | --- |
| `mysql.enabled` | `-mysql-enabled` / `ADV_MYSQL_ENABLED` | `false` |
| `mysql.host` | `ADV_MYSQL_HOST` | `127.0.0.1` |
| `mysql.port` | `ADV_MYSQL_PORT` | `3306` |
| `mysql.username` | `ADV_MYSQL_USERNAME` | 空 |
| `mysql.password` | `ADV_MYSQL_PASSWORD` | 空 |
| `mysql.database` | `ADV_MYSQL_DATABASE` | 空 |
| `mysql.tls` | — | `false` |
| `mysql.connect_timeout` | — | `5s` |
| `mysql.max_open_conns` | — | `20` |
| `mysql.max_idle_conns` | — | `5` |
| `mysql.conn_max_lifetime` | — | `3m` |

使用已有的测试库时，在当前终端预先设置 `ADV_MYSQL_PASSWORD` 和 `ADV_ADMIN_TOKEN`，按需替换下列地址、用户名和库名。

```sh
ADV_MYSQL_ENABLED=true ADV_MYSQL_HOST=127.0.0.1 ADV_MYSQL_PORT=3306 \
ADV_MYSQL_USERNAME=adv ADV_MYSQL_DATABASE=adv_dev \
go run main.go -config= -log-dir=
```

启用后用户名、库名不能为空，最大连接数和连接时限须为正数，空闲连接数应在 0 和最大连接数之间。连接使用 `utf8mb4`，时间按进程本地时区解析，`mysql.tls: true` 启用 TLS 及服务端证书校验。

服务启动时检查连接，连接失败则退出。程序不会建库、建表或执行迁移。报表需要对 `account_insights` 表的读取权限，按 `code` 筛选，按 `id` 倒序排列。可在测试库执行以下只读查询核对[报表模型](../internal/model/account_insight.go)所需的列。

```sql
SELECT id, name, code, spend, start_at, end_at
FROM account_insights
ORDER BY id DESC
LIMIT 1;
```

[广告报表](api.md#广告报表)列表和导出需要对 `account_adv_reports` 表的 SELECT 权限。请核对[字段定义](../internal/model/account_adv_report.go)，其中 `id` 为无符号主键，`start_at` 和 `end_at` 为 DATE，`spend` 和 `dollar` 为 DECIMAL(10,2)。

[账户需求](api.md#账户需求)使用已有的 InnoDB 表 `account_demands`，字段见[数据模型](../internal/model/account_demand.go)。需要 `id` 自增主键、`order_no` 唯一索引以及[接口说明](api.md#新增账户需求)中的列默认值。列表和详情需要 SELECT 权限，新增、修改和删除还分别需要 INSERT、UPDATE 和 DELETE 权限。新增和修改会在同一事务中回读保存结果。

## 代理和出站请求

| YAML 字段 | 命令行参数 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `proxy.urls` | `-proxies` | 空列表 | 参数用英文逗号分隔，`-proxies=` 清空 |
| `proxy.failure_threshold` | `-proxy-failures` | `3` | 进入冷却的连续失败次数 |
| `proxy.cooldown` | `-proxy-cooldown` | `30s` | 到期后可再次参与轮询 |
| `outbound.request_timeout` | `-request-timeout` | `15s` | 出站请求的总超时 |

阈值和时长均须大于零。程序不读取 `PROXY_URLS`。也可以使用[代理管理接口](api.md#代理管理)动态增删，变更只影响当前进程。无可用代理时，共享出站客户端返回错误，不会自动直连。

## 日志与追踪

| YAML 字段 | 参数或环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `log.level` | `-log-level` | `info` | `debug`、`info`、`warn`、`error` |
| `log.format` | `-log-format` | `json` | 终端支持 `json` 或 `text`，文件始终为 [JSON Lines](operations.md#日志) |
| `log.dir` | `-log-dir` | `logs` | 相对工作目录解析，空值关闭文件输出 |
| `trace.enabled` | `-trace-enabled` | `true` | 生成追踪 ID 并传播上下文 |
| `trace.service_name` | — | `adv-api` | 追踪开启时不能为空 |
| `trace.endpoint` | `-trace-endpoint` / `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | 空 | OTLP/HTTP 完整地址，留空时不上报 |
| `trace.sample_ratio` | `-trace-sample-ratio` | `1` | 新链路采样比例，范围为 0 到 1 |

上报地址需要使用 HTTP 或 HTTPS，不能包含凭据、查询参数和片段。日志字段、脱敏行为及上报示例见[运行与排障](operations.md)。
