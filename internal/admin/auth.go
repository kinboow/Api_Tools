package admin

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"mcp-platform/internal/model"
)

type AuthConfig struct {
	Username    string
	Password    string
	JWTSecret   string
	TokenTTL    time.Duration
	RequireAuth bool
	APIKey      string
}

type authLoginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	RememberMe bool   `json:"rememberMe"`
}

type authUser struct {
	ID          string                  `json:"id"`
	Username    string                  `json:"username"`
	Phone       string                  `json:"phone,omitempty"`
	Role        string                  `json:"role"`
	Permissions []model.AdminPermission `json:"permissions,omitempty"`
}

type authLoginResponse struct {
	Token     string   `json:"token"`
	TokenType string   `json:"tokenType"`
	ExpiresAt string   `json:"expiresAt"`
	User      authUser `json:"user"`
}

type jwtClaims struct {
	Sub         string                  `json:"sub"`
	Username    string                  `json:"username"`
	Role        string                  `json:"role"`
	Permissions []model.AdminPermission `json:"permissions,omitempty"`
	Exp         int64                   `json:"exp"`
	Iat         int64                   `json:"iat"`
}

func (s *Server) RegisterAuthPublic(mux *http.ServeMux, cfg AuthConfig) {
	mux.HandleFunc("/auth/login", s.handleAuthLogin(cfg))
}

func (s *Server) handleAuthLogin(cfg AuthConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
			return
		}
		var in authLoginRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求参数格式不正确"})
			return
		}
		user, err := s.authenticateAdminUser(cfg, strings.TrimSpace(in.Username), in.Password)
		if err != nil {
			status := http.StatusUnauthorized
			if err.Error() == "账号已被禁用" {
				status = http.StatusForbidden
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		ttl := cfg.TokenTTL
		if ttl <= 0 {
			ttl = 24 * time.Hour
		}
		if in.RememberMe {
			ttl = 10 * 24 * time.Hour
		}
		now := time.Now()
		expiresAt := now.Add(ttl)
		token, err := signJWT(jwtClaims{Sub: user.ID, Username: user.Username, Role: user.RoleID, Permissions: user.Permissions, Iat: now.Unix(), Exp: expiresAt.Unix()}, cfg.JWTSecret)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if user.ID != "" {
			_ = s.store.TouchAdminUserLastLogin(user.ID, now)
		}
		writeJSON(w, http.StatusOK, authLoginResponse{
			Token:     token,
			TokenType: "Bearer",
			ExpiresAt: expiresAt.Format(time.RFC3339),
			User: authUser{
				ID:          user.ID,
				Username:    user.Username,
				Phone:       maskPhone(user.Phone),
				Role:        firstNonEmpty(user.RoleName, user.RoleID, "管理员"),
				Permissions: user.Permissions,
			},
		})
	}
}

func AdminAuthMiddleware(next http.Handler, cfg AuthConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !cfg.RequireAuth {
			next.ServeHTTP(w, r)
			return
		}
		if cfg.APIKey != "" && r.Header.Get("X-API-Key") == cfg.APIKey {
			next.ServeHTTP(w, r)
			return
		}
		claims, err := validateBearerJWT(r.Header.Get("Authorization"), cfg.JWTSecret)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
			return
		}
		if claims.Sub == "" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "没有权限访问该资源"})
			return
		}
		required := requiredPermissionForRequest(r)
		if required != "" && !hasPermission(claims, required) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "没有权限访问该资源"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authenticateAdminUser(cfg AuthConfig, username string, password string) (model.AdminUser, error) {
		if username == "" || strings.TrimSpace(password) == "" {
			return model.AdminUser{}, fmt.Errorf("用户名或密码错误")
		}
		count, err := s.store.CountAdminUsers()
		if err == nil && count > 0 {
			user, ok, getErr := s.store.GetAdminUserByUsername(username)
			if getErr != nil {
				return model.AdminUser{}, getErr
			}
			if !ok {
				return model.AdminUser{}, fmt.Errorf("用户名或密码错误")
			}
			if !user.Enabled {
				return model.AdminUser{}, fmt.Errorf("账号已被禁用")
			}
			if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
				return model.AdminUser{}, fmt.Errorf("用户名或密码错误")
			}
			return user, nil
		}
		if username != strings.TrimSpace(cfg.Username) || password != cfg.Password {
			return model.AdminUser{}, fmt.Errorf("用户名或密码错误")
		}
		return model.AdminUser{
			ID:          cfg.Username,
			Username:    cfg.Username,
			RoleID:      "role_super_admin",
			RoleName:    "超级管理员",
			Enabled:     true,
			Permissions: []model.AdminPermission{model.PermissionAll},
		}, nil
}

func requiredPermissionForRequest(r *http.Request) model.AdminPermission {
	path := r.URL.Path
	switch {
	case strings.HasPrefix(path, "/admin/users"):
		if r.Method == http.MethodGet {
			return model.PermissionUserRead
		}
		return model.PermissionUserWrite
	case strings.HasPrefix(path, "/admin/roles"):
		if r.Method == http.MethodGet {
			return model.PermissionRoleRead
		}
		return model.PermissionRoleWrite
	case strings.HasPrefix(path, "/admin/upstream-mcps"):
		if strings.Contains(path, "/sync-tools") {
			return model.PermissionToolsSync
		}
		if strings.Contains(path, "/tools") {
			return model.PermissionToolsRead
		}
		if r.Method == http.MethodGet {
			return model.PermissionUpstreamRead
		}
		return model.PermissionUpstreamWrite
	case strings.HasPrefix(path, "/admin/call-logs"):
		return model.PermissionLogsRead
	case strings.HasPrefix(path, "/admin/dashboard/summary"):
		return model.PermissionDashboardRead
	case strings.HasPrefix(path, "/admin/api-keys"):
		if r.Method == http.MethodGet {
			return model.PermissionAPIKeyRead
		}
		return model.PermissionAPIKeyWrite
	case strings.HasPrefix(path, "/admin/oceanengine/oauth/credentials"):
		if r.Method == http.MethodGet {
			return model.PermissionOAuthRead
		}
		return model.PermissionOAuthWrite
	case strings.HasPrefix(path, "/admin/oceanengine/oauth/"):
		return model.PermissionOAuthWrite
	case strings.HasPrefix(path, "/admin/deepseek/chat"):
		return model.PermissionToolsSync
	case strings.HasPrefix(path, "/admin/report-sync/"):
		return model.PermissionToolsSync
	case strings.HasPrefix(path, "/internal/report-sync/run"):
		return model.PermissionToolsSync
	case strings.HasPrefix(path, "/internal/mcp-proxy/tools/call"):
		return model.PermissionToolsSync
	default:
		return ""
	}
}

func hasPermission(claims jwtClaims, required model.AdminPermission) bool {
	if required == "" {
		return true
	}
	if claims.Role == "role_super_admin" {
		return true
	}
	for _, item := range claims.Permissions {
		if item == model.PermissionAll || item == required {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func maskPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if len(phone) < 7 {
		return phone
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

func signJWT(claims jwtClaims, secret string) (string, error) {
	if strings.TrimSpace(secret) == "" {
		return "", fmt.Errorf("管理员 JWT 密钥未配置")
	}
	header := map[string]string{"alg": "HS256", "typ": "JWT"}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	unsigned := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func validateBearerJWT(header string, secret string) (jwtClaims, error) {
	if !strings.HasPrefix(header, "Bearer ") {
		return jwtClaims{}, fmt.Errorf("缺少登录凭证，请重新登录")
	}
	return validateJWT(strings.TrimSpace(strings.TrimPrefix(header, "Bearer ")), secret)
}

func validateJWT(token string, secret string) (jwtClaims, error) {
	if strings.TrimSpace(secret) == "" {
		return jwtClaims{}, fmt.Errorf("管理员 JWT 密钥未配置")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return jwtClaims{}, fmt.Errorf("登录凭证格式不正确，请重新登录")
	}
	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	expected := mac.Sum(nil)
	actual, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(actual, expected) {
		return jwtClaims{}, fmt.Errorf("登录凭证签名校验失败，请重新登录")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return jwtClaims{}, fmt.Errorf("登录凭证内容不正确，请重新登录")
	}
	var claims jwtClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return jwtClaims{}, fmt.Errorf("登录凭证信息不正确，请重新登录")
	}
	if claims.Exp <= time.Now().Unix() {
		return jwtClaims{}, fmt.Errorf("登录已过期，请重新登录")
	}
	return claims, nil
}
