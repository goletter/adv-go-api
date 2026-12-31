# adv-api 文档

| 需要做什么 | 从这里开始 |
| --- | --- |
| 本地启动，确认接口可用 | [本地联调](#本地联调) |
| 对接账户需求、报表和代理管理 | [HTTP 接口](api.md) · [OpenAPI 3.1](openapi.yaml) |
| 生成接口文档并导入 Apifox | [导入 Apifox](#导入-apifox) |
| 切换环境、连接数据库或设置初始代理 | [配置参考](configuration.md) |
| 构建镜像、平滑重启、挂载私有配置 | [Docker 部署](../deploy/docker/README.md) |
| 排查启动失败、接口报错和追踪问题 | [运行与排障](operations.md) |
| 了解目录、增加接口、运行测试 | [开发指南](development.md) · [代理池用法](../pkg/proxypool/README.md) |

## 导入 Apifox

可以直接导入 [openapi.yaml](openapi.yaml)。更新接口后，在项目根目录执行以下命令，无需安装 Swaggo CLI、启动服务或连接 MySQL。

```sh
go generate .
```

生成器读取实际路由、Go 结构体和[接口说明](../cmd/openapi/operations.go)，通过 Swaggo 生成 `docs/openapi.yaml` 和 `docs/openapi.json`。YAML 随代码提交，JSON 仅保留在本地。两个文件都会被重新生成，无需手改。

1. 在 Apifox 项目中打开「项目设置 → 导入数据」，拖入其中一个文件，格式选择 OpenAPI/Swagger。
2. 使用可视化导入时勾选「导入 Security Scheme」，将全局鉴权应用到根目录，让未单独声明鉴权的接口继承父级。已有项目先核对合并方式，详见 [Apifox 导入说明](https://docs.apifox.com/import-openapi-swagger)。
3. 按[本地联调](#本地联调)启动服务，确认环境地址为 `http://127.0.0.1:8080`。在本地环境为 `adminToken` 填入本次启动的令牌原值，测试 `GET /api/v1/proxies`。`GET /healthz` 无需鉴权。

如果返回 401，请检查该接口的 Auth 是否覆盖了目录设置。切换到「继承父级」，或在接口上设置 Bearer Token。打开[实际请求](https://docs.apifox.com/actual-request)确认只有一个 `Authorization` 请求头、一个 `Bearer` 前缀。

调试账户需求列表时，在 Params 取消勾选不用的参数。省略分页参数会使用默认值，勾选后留空会发送 `page=` 等空值并返回 400。可先只发送 `page=1&page_size=20`，需要筛选时再勾选并填写 `type`、`status` 等字段。

## 本地联调

使用 [go.mod](../go.mod) 指定的 Go 1.27.4 或兼容的更高版本。以下步骤在项目根目录执行，只监听本机，跳过仓库配置、MySQL 和外部追踪上报。

**终端一** 生成一个临时令牌并启动服务。该令牌只用于这次本地联调。

```sh
export ADV_ADMIN_TOKEN="$(openssl rand -hex 32)"
printf '%s\n' "$ADV_ADMIN_TOKEN"
go run main.go -env=dev -config= -mysql-enabled=false -log-dir= -trace-endpoint=
```

**终端二** 先检查 HTTP 服务。然后把终端一输出的临时令牌粘贴到 `read` 提示处并按回车。

```sh
BASE=http://127.0.0.1:8080
curl -i "$BASE/healthz"
printf '输入本次联调令牌并回车\n'
read -r ADV_ADMIN_TOKEN
```

输入令牌后，在终端二单独执行下面的命令。

```sh
curl -i -H "Authorization: Bearer $ADV_ADMIN_TOKEN" "$BASE/api/v1/proxies"
```

两次请求应返回 HTTP 200。健康检查的 `data.status` 为 `ok`，新进程的代理列表为 `[]`。可以继续按[代理管理](api.md#代理管理)添加和删除测试地址。此时请求账户需求和报表接口得到 503 和 `MySQL 未启用`，请按 [MySQL 配置](configuration.md#mysql)连接测试库后再联调这些接口。

在终端一按 `Ctrl+C` 停止服务。在两个终端分别执行 `unset ADV_ADMIN_TOKEN AUTH` 清除临时令牌和请求头变量。
