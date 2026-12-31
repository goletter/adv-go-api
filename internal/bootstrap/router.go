package bootstrap

import (
	"log/slog"
	"net/http"

	"adv/internal/config"
	"adv/internal/handler"
	"adv/internal/repository"
	"adv/internal/router"
	"adv/internal/service"
)

// SetupRouter 在启动时组装业务依赖，路由包只负责注册路径与中间件。
func (s *Services) SetupRouter(auth config.AuthConfig, trustedProxyHops int) http.Handler {
	var reports service.AccountAdvReportRepository
	var insights service.AccountInsightRepository
	var demands service.AccountDemandRepository
	if s.db != nil {
		reports = repository.NewAccountAdvReport(s.db)
		insights = repository.NewAccountInsight(s.db)
		demands = repository.NewAccountDemand(s.db)
	}
	handlers := router.Handlers{
		AccountAdvReports: handler.NewAccountAdvReport(service.NewAccountAdvReportService(reports)),
		AccountDemands:    handler.NewAccountDemand(service.NewAccountDemandService(demands)),
		AccountInsights:   handler.NewAccountInsight(service.NewAccountInsightService(insights)),
		Proxies:           handler.NewProxy(service.NewProxyService(s.proxyPool)),
	}
	return router.New(slog.Default(), s.tracer, auth.AdminToken, handlers, trustedProxyHops)
}
