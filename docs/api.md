# HTTP 接口

[文档首页](README.md) · [OpenAPI 3.0](openapi.yaml) · [运行与排障](operations.md)

| 方法 | 路径 | 用途 | 鉴权 |
| --- | --- | --- | --- |
| GET | `/healthz` | [健康检查](#健康检查) | 公开 |
| GET | `/api/v1/account-insights` | [账户报表](#账户报表) | Bearer |
| GET | `/api/v1/account-insights/{id}` | [账户报表详情](#账户报表详情) | Bearer |
| GET | `/api/v1/proxies` | [列出代理](#列出代理) | Bearer |
| POST | `/api/v1/proxies` | [添加代理](#添加代理) | Bearer |
| DELETE | `/api/v1/proxies/{id}` | [删除代理](#删除代理) | Bearer |

## 调用约定

按[本地联调](README.md#本地联调)启动服务并在请求终端设置 `ADV_ADMIN_TOKEN`。以下示例使用同一个终端，端口按实际部署调整。

```sh
BASE=http://127.0.0.1:8080
API="$BASE/api/v1"
AUTH="Authorization: Bearer ${ADV_ADMIN_TOKEN:?请先设置管理令牌}"
```

只有 v1 已启用。`/api/` 下的请求先鉴权再匹配路径和方法，响应带 `Cache-Control: no-store`。鉴权失败时，401 响应带 `WWW-Authenticate: Bearer`。GET 路由还支持 HEAD，HEAD 不返回响应体。

| JSON 字段 | 类型 | 含义 |
| --- | --- | --- |
| `code` | 整数 | 与 HTTP 状态码相同 |
| `data` | 对象、数组或 null | 由接口及分页模式决定，错误和增删成功时为 null |
| `message` | 字符串 | 成功时为空，失败时说明原因 |
| `trace_id` | 字符串 | 开启追踪时与响应头 `X-Trace-ID` 相同，关闭时为空字符串 |

每个请求还有 `X-Request-ID` 响应头，可用于定位当前进程内的访问日志。以下示例中的追踪 ID 和业务数据均为演示值。

## 健康检查

```sh
curl -i http://127.0.0.1:8080/healthz
```

```json
{"code":200,"data":{"status":"ok"},"message":"","trace_id":"11112222333344445555666677778888"}
```

此接口只检查 HTTP 服务，不查询 MySQL，也不检测代理可用性。

## 账户报表

`GET /api/v1/account-insights` 按记录 ID 倒序返回。**新接入建议使用 `page` 和 `page_size`**。每个参数最多传一次，不支持未知参数。

| 参数 | 约束 |
| --- | --- |
| `code` | 有效 UTF-8 字符串，最多 100 个字符。省略或为空时不过滤，保留前导零 |
| `page` | 正整数，页码模式从 1 开始，默认 1 |
| `page_size` | 1 到 100，默认 20 |
| `limit` | 1 到 100，兼容旧客户端。不能和 `page_size` 同传 |
| `before_id` | 非负整数。大于 0 时只取 `id < before_id` 的记录，0 表示从最新记录开始。不能和 `page` 或 `page_size` 同传 |

| 查询示例 | `data` 的结构 |
| --- | --- |
| 无参数、`?code=001`、`?page_size=10` | 分页对象，默认第 1 页 |
| `?page=2&page_size=10` 或 `?page=2&limit=10` | 分页对象，第 2 页 |
| `?limit=10`、`?before_id=100`、`?limit=10&before_id=100` | 游标数组，不统计总数 |
| `?limit=10&page_size=10`、`?page=2&before_id=100` | HTTP 400，`data` 为 null |

### 页码模式

```sh
curl -sS -G "$API/account-insights" -H "$AUTH" \
  --data-urlencode 'code=001' --data-urlencode 'page=1' --data-urlencode 'page_size=20'
```

```json
{
  "code": 200,
  "data": {
    "list": [
      {"id": 100, "name": "示例账户", "code": "001", "spend": "12.30",
       "start_at": "2026-01-01T00:00:00+08:00", "end_at": null}
    ],
    "page": 1,
    "page_size": 20,
    "total": 1,
    "total_pages": 1
  },
  "message": "",
  "trace_id": "11112222333344445555666677778888"
}
```

记录的 `code` 和金额 `spend` 都是字符串。时间为 RFC 3339 格式或 null。`total` 和 `total_pages` 是筛选后的总条数和总页数。超出末页时 `list` 为 `[]`，仍保留统计值。没有匹配记录时两项统计值均为 0。

### 游标模式

首页传 `limit`。下一页将上次响应最后一条记录的 `id` 传给 `before_id`，并保持筛选条件不变。没有更多记录时 `data` 为 `[]`。

```sh
curl -sS "$API/account-insights?code=001&limit=20" -H "$AUTH"
# 假设上一页最后一条记录的 id 为 101
curl -sS "$API/account-insights?code=001&limit=20&before_id=101" -H "$AUTH"
```

```json
{
  "code": 200,
  "data": [
    {"id": 100, "name": "示例账户", "code": "001", "spend": "12.30",
     "start_at": "2026-01-01T00:00:00+08:00", "end_at": null}
  ],
  "message": "",
  "trace_id": "11112222333344445555666677778888"
}
```

## 账户报表详情

`GET /api/v1/account-insights/{id}` 按报表记录 ID 查询。使用页码模式的 `data.list[].id` 或游标模式的 `data[].id`。同一账户编码 `code` 可以对应多条报表记录。

```sh
curl -sS "$API/account-insights/100" -H "$AUTH"
```

成功时 `data` 为单条记录，字段与列表项一致。

```json
{
  "code": 200,
  "data": {
    "id": 100,
    "name": "示例账户",
    "code": "001",
    "spend": "12.30",
    "start_at": "2026-01-01T00:00:00+08:00",
    "end_at": null
  },
  "message": "",
  "trace_id": "11112222333344445555666677778888"
}
```

`id` 必须是 1 到 18446744073709551615 之间的十进制整数。无效 ID 返回 400，记录不存在返回 404 和 `账户报表不存在`。MySQL 未启用时返回 503，查询失败返回 500。

## 代理管理

代理池属于单个服务进程。动态增删不会写回 YAML，也不会同步到其他副本。重启后从初始配置重新加载，ID 重新分配。

### 添加代理

```sh
curl -sS -X POST "$API/proxies" -H "$AUTH" \
  -H 'Content-Type: application/json' -d '{"url":"http://127.0.0.1:7890"}'
```

请求体上限为 16 KiB，只接受一个 JSON 对象和 `url` 字段。支持 `http`、`https`、`socks5` 和 `socks5h`。地址需要主机名，显式端口范围为 1 到 65535，路径只能为空或 `/`，不能带查询参数或片段。

成功返回 HTTP 200，`data` 为 null。重复添加同一地址也返回成功，保留已有 ID 和健康状态。添加时不主动测试连接。需要 ID 时再查询列表。

### 列出代理

```sh
curl -sS "$API/proxies" -H "$AUTH"
```

```json
{
  "code": 200,
  "data": [
    {"id": 1, "url": "http://127.0.0.1:7890", "failures": 0, "available": true}
  ],
  "message": "",
  "trace_id": "11112222333344445555666677778888"
}
```

`url` 隐藏用户名和密码。`failures` 为连续失败次数，`available` 表示当前能否参与轮询，无法保证端点连通。只有冷却中才会出现 `cooldown_until`，其值是 RFC 3339 时间。空池返回 `[]`。

### 删除代理

将下方的 `1` 替换为本次列表返回的 ID。

```sh
curl -sS -X DELETE "$API/proxies/1" -H "$AUTH"
```

成功返回 HTTP 200，`data` 为 null。删除不取消已发出的请求。ID 必须为正整数，同一进程内删除后不会复用。再次删除同一 ID 返回 404。

## 错误处理

```json
{"code":400,"data":null,"message":"page 必须是正整数","trace_id":"11112222333344445555666677778888"}
```

| 状态码 | 常见原因 |
| --- | --- |
| 400 | 查询参数冲突、重复或超出范围，代理地址、请求体或 ID 无效 |
| 401 | 缺少 Bearer 令牌或值不匹配 |
| 404 | 接口路径、报表记录或要删除的代理不存在 |
| 405 | 已注册的管理路径不支持当前方法，响应头 `Allow` 列出可用方法 |
| 500 | 数据库查询失败或服务内部异常 |
| 503 | 未配置管理令牌，或查询报表时未启用 MySQL。可根据 `message` 区分 |

更多定位方法见[运行与排障](operations.md#快速定位)。
