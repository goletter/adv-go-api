# adv-api 文档

| 需要做什么 | 从这里开始 |
| --- | --- |
| 本地启动，确认接口可用 | [本地联调](#本地联调) |
| 对接账户需求、报表和代理管理 | [HTTP 接口](api.md) · [OpenAPI 3.0](openapi.yaml) |
| 切换环境、连接数据库或设置初始代理 | [配置参考](configuration.md) |
| 构建镜像、平滑重启、挂载私有配置 | [Docker 部署](../deploy/docker/README.md) |
| 排查启动失败、接口报错和追踪问题 | [运行与排障](operations.md) |
| 了解目录、增加接口、运行测试 | [开发指南](development.md) · [代理池用法](../pkg/proxypool/README.md) |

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
