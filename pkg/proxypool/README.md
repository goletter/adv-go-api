# 代理池

并发安全的内存代理池，支持 HTTP、HTTPS、SOCKS5 和 SOCKS5H 代理 URL（包括用户名密码认证）。轮询选择可用代理，支持动态增删；全部不可用时返回 `ErrNoProxy`，不会自动直连。

```go
pool, err := proxypool.New(proxypool.Config{
    Proxies: []string{"http://127.0.0.1:8080", "socks5://127.0.0.1:1080"},
    FailureThreshold: 3,
    Cooldown: 30 * time.Second,
})
if err != nil {
    return err
}
transport := http.DefaultTransport.(*http.Transport).Clone()
transport.Proxy = pool.Proxy
defer transport.CloseIdleConnections()
client := &http.Client{Transport: transport, Timeout: 15 * time.Second}
_ = client // 使用 client 发起请求
```

导入路径为 `adv/pkg/proxypool`。阈值和冷却时间填零时分别使用 3 次和 30 秒。`Add` 幂等，`Remove` 返回是否删除成功，`Len` 包含冷却中的代理。

`List()` 返回代理 ID、去除用户名密码的地址、失败次数和冷却状态快照；`RemoveID(id)` 可按 ID 删除。ID 仅在当前池生命周期内有效，删除后不复用。`Available` 表示允许选择，不代表已通过主动探测。删除不会取消已经发出的请求。

`http.Transport.Proxy` 回调仅负责选择代理，不会自动反馈请求结果。需要健康管理时，先通过 `pool.Next()` 获取代理，再使用 `http.ProxyURL(proxyURL)` 配置对应 transport；根据请求结果调用 `pool.ReportFailure(proxyURL.String())` 或 `pool.ReportSuccess(proxyURL.String())`。建议按代理复用 transport 并在结束使用时关闭空闲连接。

失败达到阈值后暂停选择该代理，冷却结束后自动恢复候选资格；这不代表主动探测已确认健康。成功报告立即重置失败次数并解除冷却。业务 HTTP 状态码不一定意味着代理故障，应由调用方决定是否报告失败。本包不自动重试请求，避免重复执行有副作用的操作。
