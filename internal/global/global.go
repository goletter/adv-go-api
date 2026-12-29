// Package global 提供进程共享的服务。由 bootstrap 在启动时初始化，
// 业务代码只在服务运行期间引用，统一由 bootstrap 关闭。
package global

import (
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"

	"adv/pkg/proxypool"
)

var (
	DB         *gorm.DB // 未启用 MySQL 时为 nil
	Logger     = slog.Default()
	ProxyPool  *proxypool.Pool
	HTTPClient *http.Client // 通过共享代理池发送请求
	Tracer     trace.Tracer // 未启用链路追踪时为 nil
)
