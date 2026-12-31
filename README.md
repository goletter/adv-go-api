# adv-api

Go HTTP 服务，提供 MySQL 账户需求管理、账户报表和广告报表查询与导出、内存代理池管理。报表支持页码和游标两种查询方式，代理支持动态增删、轮询和失败冷却。

[文档首页](docs/README.md) · [接口说明](docs/api.md) · [OpenAPI](docs/openapi.yaml) · [配置参考](docs/configuration.md) · [Docker 部署](deploy/docker/README.md)

## 本地启动

需要 Go 1.27.4 或兼容的更高版本。在项目根目录执行以下命令，跳过本地配置文件和 MySQL，只输出终端日志。

```sh
go run main.go -env=dev -config= -mysql-enabled=false -log-dir= -trace-endpoint=
```

另开终端检查服务，返回 HTTP 200 且 `data.status` 为 `ok` 即可。按 `Ctrl+C` 优雅退出。

```sh
curl -i http://127.0.0.1:8080/healthz
```

去掉 `-config=` 会读取当前工作目录的 `config.yaml`。仓库配置启用了 MySQL，请先确认连接目标。只想测试管理接口时，可按[本地联调](docs/README.md#本地联调)使用临时令牌。

[定时任务](docs/configuration.md#定时任务)默认关闭。用 `go run main.go -config= -scheduler-enabled -log-dir=` 试运行，每 10 秒会看到一条 `heartbeat` 日志。也可以按 Cron 表达式定时投递 RabbitMQ 消息。

## Docker 启动与平滑重启

```sh
./deploy/docker/deploy.sh
```

首次启动和更新都使用以上命令。正常运行时有一个 API 容器、一个 Caddy 网关和一个 [Redis](docs/configuration.md#redis) 容器，默认发布到宿主机的 `127.0.0.1:8080`，不加载根目录的 `config.yaml`。已有单容器部署请先查看[迁移说明](deploy/docker/README.md#从单容器部署迁移)。

[RabbitMQ](docs/configuration.md#rabbitmq) 默认关闭。[队列用法](pkg/queue/README.md)提供 JSON 投递与消费示例。需要消息队列时，可连接现有服务，也可按 [Docker 配置](deploy/docker/README.md#rabbitmq) 启用内置实例。

## 接口

运行 `go generate .`，按已注册的路由、Go 结构体和集中维护的接口说明生成 OpenAPI 3.1 文档。详见[导入 Apifox](docs/README.md#导入-apifox)。

管理接口要求 `Authorization: Bearer <令牌>`。启动时未设置管理令牌会返回 503。健康检查无需令牌，不检测数据库或代理状态。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | [健康检查](docs/api.md#健康检查) |
| GET、POST | `/api/v1/account-demands` | [账户需求列表和新增](docs/api.md#账户需求)，需要启用 MySQL |
| GET、PUT、PATCH、DELETE | `/api/v1/account-demands/{id}` | [查看、修改、删除账户需求](docs/api.md#查看修改和删除) |
| GET | `/api/v1/account-adv-reports` | [广告报表列表](docs/api.md#广告报表) |
| GET | `/api/v1/account-adv-reports/export` | [导出广告报表 Excel](docs/api.md#导出广告报表) |
| GET | `/api/v1/account-insights` | [账户报表和分页](docs/api.md#账户报表)，需要启用 MySQL |
| GET | `/api/v1/account-insights/export` | [导出账户报表 Excel](docs/api.md#导出账户报表) |
| GET | `/api/v1/account-insights/{id}` | [账户报表详情](docs/api.md#账户报表详情)，按报表记录 ID 查询 |
| GET | `/api/v1/proxies` | [列出代理](docs/api.md#列出代理) |
| POST | `/api/v1/proxies` | [添加代理](docs/api.md#添加代理) |
| DELETE | `/api/v1/proxies/{id}` | [删除代理](docs/api.md#删除代理) |

## 开发和运维

- [配置加载顺序与默认值](docs/configuration.md) · [MySQL 连接及表字段](docs/configuration.md#mysql)
- [代码导航和启动顺序](docs/development.md) · [新增接口](docs/development.md#新增业务接口) · [构建与测试](docs/development.md#验证)
- [运行与排障](docs/operations.md) · [日志](docs/operations.md#日志) · [链路追踪](docs/operations.md#链路追踪)
- [通用代理池](pkg/proxypool/README.md) · [Facebook 和 TikTok 示例](docs/development.md#独立示例)
