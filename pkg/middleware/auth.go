package middleware

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
)

type APIKeyAuthConfig struct {
	Required bool
	APIKey   string
	Skipper  func(*http.Request) bool
}

func APIKeyAuth(next http.Handler, cfg APIKeyAuthConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !cfg.Required || cfg.Skipper != nil && cfg.Skipper(r) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.TrimSpace(cfg.APIKey) == "" {
			writeError(w, http.StatusInternalServerError, "接口密钥鉴权已启用，但密钥未配置")
			return
		}
		got := extractAPIKey(r)
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(cfg.APIKey)) != 1 {
			writeError(w, http.StatusUnauthorized, "接口密钥无效或已缺失")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func extractAPIKey(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("X-API-Key")); v != "" {
		return v
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return strings.TrimSpace(r.URL.Query().Get("api_key"))
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
