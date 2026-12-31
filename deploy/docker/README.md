# Docker 部署

使用 Docker Engine、Buildx 和 Docker Compose v2 或更高版本。以下命令从项目根目录开始，进入部署目录后 Compose 自动读取 [docker-compose.yaml](docker-compose.yaml)。

## 启动与平滑重启

新部署、更新代码、修改 API 环境变量或重启 API 都使用 [deploy.sh](deploy.sh)。旧版直接发布 API 端口的环境请先看[迁移说明](#从单容器部署迁移)。

```sh
cd deploy/docker
docker compose config -q
./deploy.sh
docker compose ps
curl -fsS http://127.0.0.1:8080/healthz
```

健康检查返回 HTTP 200，响应中的 `data.status` 为 `ok`。只有网关发布宿主机端口，默认地址为 `127.0.0.1:8080`。API 以非 root 用户运行，使用只读文件系统，日志写到标准错误。

两个 API 实例都通过 `-trusted-proxy-hops=1` 信任一层 Caddy 网关。访问日志的 `client_ip` 取自网关转发的地址，`peer_ip` 保留直连地址。请勿将 API 端口直接向客户端发布。如果 Caddy 前面还有负载均衡器，请先核对 [Caddy 的转发头处理](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#defaults)和[可信代理配置](../../docs/configuration.md#可信代理)，否则记录的可能是负载均衡器的 IP。

部署脚本先启动 Redis 并等待健康检查通过。两个 API 共享 `redis:6379`，端口仅在 Compose 网络内可用。Redis 开启 AOF，数据保存在 `redis_data` 卷中。首次部署建议在 `.env` 设置 `ADV_REDIS_PASSWORD`，留空时无需密码。修改密码会重建 Redis，旧 API 凭据随即失效，请在维护窗口操作。可用 `docker compose exec redis redis-cli ping` 验证，预期返回 `PONG`。

| 阶段 | 运行中的 API | 运行中的网关 | 容器总数 |
| --- | --- | --- | --- |
| 正常运行 | `api` 或 `api-next` | `gateway` | 3 |
| 新实例启动并切换流量 | `api` 和 `api-next` | `gateway` | 4 |
| 切换成功、旧实例停止 | 新实例 | `gateway` | 3 |

脚本从网关读取当前后端，只构建和重建另一个实例。Compose 等待健康检查通过，网关再直接请求新实例的 `/healthz`。随后脚本通过 [Caddy 热重载](https://caddyserver.com/docs/command-line#caddy-reload)切换新请求，核对当前后端和入口响应，最后向旧实例发送 `SIGTERM`。旧容器停止后仍可在 `docker compose ps -a` 中看到。

- 新实例构建或启动失败时保留当前路由。切换或入口检查失败时，若旧实例可用，脚本会尝试恢复切换前的完整网关配置。无法确认恢复成功时保留两个实例，避免误停仍在接收请求的实例。
- 网关将生效配置保存在 `gateway_config` 卷中，重启时使用 [`--resume`](https://caddyserver.com/docs/command-line#caddy-run) 恢复。请从同一个工作目录串行发布。若上次部署被强制中断，确认没有部署进程后才可执行 `rmdir .deploy.lock`。
- 直接运行不指定服务的 `docker compose up` 会启动两个 API 容器。`docker compose restart` 会直接重启容器。日常更新请执行 `./deploy.sh`。
- **代理池保存在进程内。** 动态增删、冷却状态和 ID 不会转移到新实例。需要保留的地址请放入私有 YAML 的 `proxy.urls`，切换后重新查询 ID。启用 MySQL 时要为短暂共存的两组连接池预留容量。
- 平滑切换仅覆盖 API 更新。修改宿主机端口、重建网关或重启 Docker 引擎会影响入口可用性。Caddy 等待在途请求的上限为 45 秒，超时请求可能中断。

## RabbitMQ

默认不启动消息队列。要启用内置服务，在 `deploy/docker/.env` 中设置下面两项。用 `openssl rand -hex 32` 生成独立密码，替换示例值。

```dotenv
COMPOSE_FILE=docker-compose.yaml:docker-compose.rabbitmq.yaml
ADV_RABBITMQ_PASSWORD=替换为生成的密码
```

在部署目录运行 `./deploy.sh`。脚本会先等待 Redis 和 RabbitMQ 就绪，再启动新 API。两个 API 自动连接到 `rabbitmq:5672`。容器数量在上表基础上增加一个。RabbitMQ 使用固定主机名和 `rabbitmq_data` 数据卷，端口仅在 Compose 网络内可用。可执行 `docker compose exec rabbitmq rabbitmq-diagnostics -q check_port_connectivity` 检查监听状态。

默认用户名为 `adv`，虚拟主机为 `/`。首次初始化数据卷后，修改环境变量不会自动更新已存在的用户或密码。轮换凭据时需同步更新 RabbitMQ 和 API 配置。

连接外部 RabbitMQ 时，保留默认 Compose 文件，设置 `ADV_RABBITMQ_ENABLED=true`，并按[配置参考](../../docs/configuration.md#rabbitmq)填写容器可达的地址、凭据、虚拟主机和 TLS 选项。

## 从单容器部署迁移

旧版 `api` 直接占用宿主机端口，首次移交给网关时会有短暂中断。在维护窗口内执行以下命令，先拉取网关镜像并预构建备用 API。若有旧的 `docker-compose.override.yaml`，请先按下方示例让两个实例挂载同一份配置。

```sh
cd deploy/docker  # 从项目根目录执行
docker compose pull gateway
docker compose build api-next
docker compose stop api
./deploy.sh
```

## 修改配置

默认运行环境为 `prod`，时区为 `Asia/Shanghai`，不读取仓库根目录的 `config.yaml`。首次配置时在部署目录执行 `cp -n .env.example .env`，按需编辑 `.env`，再执行 `./deploy.sh`。同名 shell 环境变量优先于 `.env`。检查配置用 `docker compose config -q`，避免在终端打印凭据。

| 需求 | 配置 |
| --- | --- |
| 更改宿主机端口 | 设置 `ADV_PORT=18080`，在维护窗口执行 `docker compose up -d --no-deps --force-recreate gateway` |
| 启用管理接口 | 运行 `openssl rand -hex 32` 生成令牌，填入 `ADV_ADMIN_TOKEN`。未设置时管理接口返回 503 |
| 启用报表查询 | 设置 `ADV_MYSQL_ENABLED=true` 并填写 `ADV_MYSQL_HOST`、`ADV_MYSQL_PORT`、`ADV_MYSQL_USERNAME`、`ADV_MYSQL_PASSWORD`、`ADV_MYSQL_DATABASE` |
| 上报追踪数据 | `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` 填写容器可达的 OTLP/HTTP 完整地址，包含 `/v1/traces` |
| 启用[定时任务](../../docs/configuration.md#定时任务) | 设置 `ADV_SCHEDULER_ENABLED=true`，用 `ADV_SCHEDULER_JOBS` 指定 JSON 任务数组。两个 API 共享 Redis，按任务名和计划时间去重 |
| 指定 Go 模块代理 | 设置 `GOPROXY` 后执行 `./deploy.sh`。构建参数中不要填写凭据 |

Compose 不包含 MySQL。账户需求、账户报表和广告报表分别依赖已有的 `account_demands`、`account_insights` 和 `account_adv_reports` 表，程序不会自动迁移。[MySQL 配置](../../docs/configuration.md#mysql)列出了所需权限。容器内的 `127.0.0.1` 指向容器自身。连接同一 Docker 网络中的数据库时填写其服务名和容器端口。对外提供管理接口时，建议保留本机绑定并通过 HTTPS 反向代理访问。

### 可选的 YAML 配置

需要初始代理列表、MySQL TLS 或采样率等配置时，在 `deploy/docker` 新建 `config.local.yaml`，只写需要覆盖的字段，格式见[项目配置说明](../../docs/configuration.md#yaml-配置)。在同目录新建 `docker-compose.override.yaml`，Compose 会在该目录执行 `docker compose` 时自动合并它。

```yaml
services:
  api: &with-config
    volumes:
      - type: bind
        source: ./config.local.yaml
        target: /app/config.yaml
        read_only: true
        bind:
          create_host_path: false
  api-next: *with-config
```

确保容器用户 `65532:65532` 能读取文件。非空环境变量覆盖 YAML 中的对应字段。镜像启动参数固定监听 `0.0.0.0:8080` 并关闭文件日志。修改挂载的配置文件后运行 `./deploy.sh`。如果增大 `server.shutdown_timeout`，将两个 API 的 `stop_grace_period` 调整到两倍超时时间以上，为请求结束和追踪数据刷新留出时间。

## 日常操作

```sh
docker compose ps
docker compose exec -T gateway wget -qO- http://127.0.0.1:9090  # 查看当前后端
docker compose logs -f --tail=100 api api-next gateway
./deploy.sh         # 重建 API 并平滑切换
docker compose down # 停止并移除全部容器，服务将中断
```

也可在项目根目录直接构建和运行单个 API 镜像。此方式不提供平滑切换。

```sh
docker build -f deploy/docker/Dockerfile -t adv-api:local .
docker run --rm --read-only --stop-timeout 30 -p 127.0.0.1:8080:8080 adv-api:local
```
