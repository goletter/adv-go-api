package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"adv/internal/response"
)

// RequireAdmin disables management endpoints until a token is configured.
func RequireAdmin(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if token == "" {
			response.Error(w, http.StatusServiceUnavailable, "management_disabled", "尚未配置管理令牌")
			return
		}
		credentials, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(credentials), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			response.Error(w, http.StatusUnauthorized, "unauthorized", "管理令牌无效")
			return
		}
		next.ServeHTTP(w, r)
	})
}
