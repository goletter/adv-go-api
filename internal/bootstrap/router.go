package bootstrap

import (
	"net/http"

	"adv/internal/config"
	"adv/internal/global"
	"adv/internal/handler"
	"adv/internal/repository"
	"adv/internal/router"
	"adv/internal/service"
)

// SetupRouter 在启动时组装业务依赖，路由包只负责注册路径与中间件。
func SetupRouter(auth config.AuthConfig) http.Handler {
	var insights service.AccountInsightRepository
	if global.DB != nil {
		insights = repository.NewAccountInsight(global.DB)
	}
	handlers := router.Handlers{
		AccountInsights: handler.NewAccountInsight(service.NewAccountInsightService(insights)),
		Proxies:         handler.NewProxy(service.NewProxyService(global.ProxyPool)),
	}
	return router.New(global.Logger, global.Tracer, auth.AdminToken, handlers)
}
