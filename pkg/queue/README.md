# RabbitMQ 投递与消费

使用 `adv/pkg/queue`。在 `bootstrap.Services` 中将 `s.queue` 传给业务服务。独立使用时通过 `queue.New(conn)` 包装已有的 `*amqp.Connection`，连接由创建方关闭。未启用 RabbitMQ 时两个方法都返回 `queue.ErrDisabled`。

## 投递 JSON

```go
type Job struct {
    OrderNo string `json:"order_no"`
}

func publish(ctx context.Context, q queue.Client, orderNo string) error {
    ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
    defer cancel()
    return q.Publish(ctx, "orders.process", Job{OrderNo: orderNo})
}
```

客户端声明持久化队列，通过默认交换机按队列名路由，发送带消息 ID 的持久化 JSON 消息。每次投递独立使用一个通道，收到发布确认且没有退回时返回成功。确认仅表示消息已被服务端接受。等待确认超时或连接中断时，消息可能已入队。重试时使用稳定的业务编号去重。

## 消费 JSON

```go
func consume(ctx context.Context, q queue.Client, process func(context.Context, Job) error) error {
    return q.Consume(ctx, "orders.process", func(ctx context.Context, msg queue.Message) error {
        var job Job
        if err := json.Unmarshal(msg.Body, &job); err != nil || job.OrderNo == "" {
            return queue.ErrReject
        }
        return process(ctx, job)
    })
}
```

`Consume` 是阻塞调用，使用独立通道，预取量为 1。使用进程生命周期的上下文启动，取消上下文停止消费。处理函数可通过 `msg.ID` 和 `msg.Redelivered` 识别消息及重投状态。业务操作应支持重复执行。

| 处理函数返回 | 消息处置 | 消费循环 |
| --- | --- | --- |
| `nil` | ACK 确认 | 继续 |
| `queue.ErrReject` 或包装该错误 | 拒绝且不重新入队。配置死信交换机后按其规则处理，否则丢弃 | 继续 |
| 其他错误 | NACK 请求重新入队 | 返回错误，由调用方决定何时重启消费，避免立即反复重试 |

确认或拒绝操作本身失败时，消费循环也会返回错误。队列名必须为非空 UTF-8 字符串，最多 255 字节，不能以 `amq.` 开头。已有队列需要与持久化、非独占、不自动删除的声明一致。

[连接配置](../../docs/configuration.md#rabbitmq) · [收发联调](../../docs/development.md#使用-rabbitmq)
