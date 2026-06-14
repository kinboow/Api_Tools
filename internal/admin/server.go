package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"mcp-platform/internal/ai"
	"mcp-platform/internal/localtools"
	"mcp-platform/internal/model"
	"mcp-platform/internal/proxy"
	"mcp-platform/pkg/mcpproto"
)

type Server struct {
	store     proxy.Repository
	client    *proxy.Client
	local     *localtools.Service
	ai        deepSeekChatter
	docsRoot  string
	mcpClient MCPClientConfig
}

type deepSeekChatter interface {
	Enabled() bool
	Chat(ctx context.Context, req ai.ChatRequest, callTool func(context.Context, string, map[string]any) (mcpproto.ToolsCallResult, string, error)) (ai.ChatResponse, error)
}

func NewServer(store proxy.Repository, client *proxy.Client, local *localtools.Service, aiService deepSeekChatter, docsRoot string, mcpCfg ...MCPClientConfig) *Server {
	var mcp MCPClientConfig
	if len(mcpCfg) > 0 {
		mcp = mcpCfg[0]
	}
	return &Server{store: store, client: client, local: local, ai: aiService, docsRoot: docsRoot, mcpClient: mcp}
}

type adminRoleUpsertRequest struct {
	Name        string                  `json:"name"`
	Description string                  `json:"description"`
	Permissions []model.AdminPermission `json:"permissions"`
	IsSystem    bool                    `json:"isSystem"`
}

type adminUserCreateRequest struct {
	Username string `json:"username"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Password string `json:"password"`
	RoleID   string `json:"roleId"`
	Enabled  *bool  `json:"enabled"`
}

type apiKeyUpsertRequest struct {
	Name    string `json:"name"`
	Key     string `json:"key"`
	Scope   string `json:"scope"`
	Enabled *bool  `json:"enabled"`
}

type adminUserUpdateRequest struct {
	Username string `json:"username"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	RoleID   string `json:"roleId"`
	Enabled  *bool  `json:"enabled"`
}

type adminUserResetPasswordRequest struct {
	Password string `json:"password"`
}

func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("/admin/upstream-mcps", s.handleUpstreams)
	mux.HandleFunc("/admin/upstream-mcps/", s.handleUpstreamByID)
	mux.HandleFunc("/admin/users", s.handleAdminUsers)
	mux.HandleFunc("/admin/users/", s.handleAdminUserByID)
	mux.HandleFunc("/admin/roles", s.handleAdminRoles)
	mux.HandleFunc("/admin/roles/", s.handleAdminRoleByID)
	mux.HandleFunc("/admin/call-logs", s.handleLogs)
	mux.HandleFunc("/admin/dashboard/summary", s.handleDashboardSummary)
	mux.HandleFunc("/admin/api-keys", s.handleAPIKeys)
	mux.HandleFunc("/admin/api-keys/", s.handleAPIKeyByID)
	mux.HandleFunc("/admin/oceanengine/oauth/credentials", s.handleOceanEngineCredentials)
	mux.HandleFunc("/admin/oceanengine/oauth/authorize-url", s.handleOceanEngineAuthorizeURL)
	mux.HandleFunc("/admin/oceanengine/oauth/exchange-register", s.handleOceanEngineExchangeRegister)
	mux.HandleFunc("/admin/oceanengine/oauth/refresh-now", s.handleOceanEngineRefreshNow)
	mux.HandleFunc("/admin/report-sync/run", s.handleAdminReportSyncRun)
	mux.HandleFunc("/admin/report-sync/run/stream", s.handleAdminReportSyncRunStream)
	mux.HandleFunc("/admin/report-sync/runs/", s.handleAdminReportSyncRunByID)
	mux.HandleFunc("/admin/deepseek/chat", s.handleDeepSeekChat)
	mux.HandleFunc("/internal/mcp-proxy/tools/call", s.handleInternalCall)
	mux.HandleFunc("/internal/report-sync/run", s.handleInternalReportSync)
}

func (s *Server) handleUpstreams(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.ListUpstreams()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, items)
	case http.MethodPost:
		var in model.UpstreamMCP
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		item, err := s.store.CreateUpstream(in)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, item)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
	}
}

func (s *Server) handleUpstreamByID(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/admin/upstream-mcps/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "资源不存在"})
		return
	}
	id := parts[0]
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var patch model.UpstreamMCP
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		item, ok, err := s.store.UpdateUpstream(id, patch)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "上游 MCP 不存在"})
			return
		}
		writeJSON(w, http.StatusOK, item)
		return
	}
	if len(parts) == 2 && parts[1] == "test" && r.Method == http.MethodPost {
		up, ok, err := s.store.GetUpstream(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "上游 MCP 不存在"})
			return
		}
		_, err = s.client.ListTools(r.Context(), up)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"status": "失败", "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "正常"})
		return
	}
	if len(parts) == 2 && parts[1] == "sync-tools" && r.Method == http.MethodPost {
		up, ok, err := s.store.GetUpstream(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "上游 MCP 不存在"})
			return
		}
		tools, err := s.client.ListTools(r.Context(), up)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		published, err := s.store.ReplaceTools(up, proxy.PublishTools(up, tools))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, published)
		return
	}
	if len(parts) == 2 && parts[1] == "tools" && r.Method == http.MethodGet {
		items, err := s.store.ListToolsByUpstream(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, items)
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "资源不存在"})
}

func (s *Server) handleAdminRoles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.ListAdminRoles()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, items)
	case http.MethodPost:
		var in adminRoleUpsertRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求参数格式不正确"})
			return
		}
		role, err := s.store.CreateAdminRole(model.AdminRole{
			ID:          proxy.NewID("role"),
			Name:        strings.TrimSpace(in.Name),
			Description: strings.TrimSpace(in.Description),
			Permissions: normalizePermissions(in.Permissions),
			IsSystem:    in.IsSystem,
		})
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, role)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
	}
}

func (s *Server) handleAdminRoleByID(w http.ResponseWriter, r *http.Request) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/roles/"), "/")
	if id == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "角色不存在"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		item, ok, err := s.store.GetAdminRole(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "角色不存在"})
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodPatch:
		current, ok, err := s.store.GetAdminRole(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "角色不存在"})
			return
		}
		var in adminRoleUpsertRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求参数格式不正确"})
			return
		}
		patch := model.AdminRole{
			Name:        strings.TrimSpace(in.Name),
			Description: strings.TrimSpace(in.Description),
			Permissions: normalizePermissions(in.Permissions),
			IsSystem:    current.IsSystem,
		}
		item, ok, err := s.store.UpdateAdminRole(id, patch)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "角色不存在"})
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodDelete:
		current, ok, err := s.store.GetAdminRole(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "角色不存在"})
			return
		}
		if current.IsSystem {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "系统内置角色不允许删除"})
			return
		}
		users, err := s.store.ListAdminUsers()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		for _, user := range users {
			if user.RoleID == id {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "该角色已被用户使用，无法删除"})
				return
			}
		}
		if err := s.store.DeleteAdminRole(id); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
	}
}

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.ListAdminUsers()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, items)
	case http.MethodPost:
		var in adminUserCreateRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求参数格式不正确"})
			return
		}
		user, err := s.createAdminUser(in)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, user)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
	}
}

func (s *Server) handleAdminUserByID(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/users/"), "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	id := parts[0]
	if len(parts) == 2 && parts[1] == "reset-password" {
		s.handleAdminUserResetPassword(w, r, id)
		return
	}
	switch r.Method {
	case http.MethodGet:
		item, ok, err := s.store.GetAdminUser(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodPatch:
		var in adminUserUpdateRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求参数格式不正确"})
			return
		}
		item, err := s.updateAdminUser(id, in)
		if err != nil {
			status := http.StatusBadRequest
			if err.Error() == "用户不存在" {
				status = http.StatusNotFound
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodDelete:
		if err := s.store.DeleteAdminUser(id); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
	}
}

func (s *Server) handleAdminUserResetPassword(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	var in adminUserResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求参数格式不正确"})
		return
	}
	password := strings.TrimSpace(in.Password)
	if len(password) < 6 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "密码长度不能少于 6 位"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	item, ok, err := s.store.UpdateAdminUser(id, model.AdminUser{PasswordHash: string(hash)})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) createAdminUser(in adminUserCreateRequest) (model.AdminUser, error) {
	username := strings.TrimSpace(in.Username)
	phone := strings.TrimSpace(in.Phone)
	email := strings.TrimSpace(in.Email)
	password := strings.TrimSpace(in.Password)
	roleID := strings.TrimSpace(in.RoleID)
	if username == "" || phone == "" || password == "" {
		return model.AdminUser{}, fmt.Errorf("用户名、手机号和密码不能为空")
	}
	if len(password) < 6 {
		return model.AdminUser{}, fmt.Errorf("密码长度不能少于 6 位")
	}
	role, ok, err := s.store.GetAdminRole(roleID)
	if err != nil {
		return model.AdminUser{}, err
	}
	if !ok {
		return model.AdminUser{}, fmt.Errorf("角色不存在")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return model.AdminUser{}, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return s.store.CreateAdminUser(model.AdminUser{
		ID:           proxy.NewID("user"),
		Username:     username,
		Phone:        phone,
		Email:        email,
		PasswordHash: string(hash),
		RoleID:       role.ID,
		Enabled:      enabled,
	})
}

func (s *Server) updateAdminUser(id string, in adminUserUpdateRequest) (model.AdminUser, error) {
	current, ok, err := s.store.GetAdminUser(id)
	if err != nil {
		return model.AdminUser{}, err
	}
	if !ok {
		return model.AdminUser{}, fmt.Errorf("用户不存在")
	}
	patch := model.AdminUser{
		Username: strings.TrimSpace(in.Username),
		Phone:    strings.TrimSpace(in.Phone),
		Email:    strings.TrimSpace(in.Email),
	}
	if in.RoleID != "" {
		role, roleOK, roleErr := s.store.GetAdminRole(strings.TrimSpace(in.RoleID))
		if roleErr != nil {
			return model.AdminUser{}, roleErr
		}
		if !roleOK {
			return model.AdminUser{}, fmt.Errorf("角色不存在")
		}
		patch.RoleID = role.ID
	}
	if in.Enabled != nil {
		patch.Enabled = *in.Enabled
	} else {
		patch.Enabled = current.Enabled
	}
	item, ok, err := s.store.UpdateAdminUser(id, patch)
	if err != nil {
		return model.AdminUser{}, err
	}
	if !ok {
		return model.AdminUser{}, fmt.Errorf("用户不存在")
	}
	return item, nil
}

func normalizePermissions(items []model.AdminPermission) []model.AdminPermission {
	if len(items) == 0 {
		return []model.AdminPermission{}
	}
	seen := make(map[model.AdminPermission]struct{}, len(items))
	result := make([]model.AdminPermission, 0, len(items))
	for _, item := range items {
		value := model.AdminPermission(strings.TrimSpace(string(item)))
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func (s *Server) handleInternalCall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	var in model.ProxyCallRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	up, ok, err := s.store.GetUpstream(in.UpstreamID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "上游 MCP 不存在"})
		return
	}
	start := time.Now()
	res, err := s.client.CallTool(r.Context(), up, in.ToolName, in.Arguments)
	log := model.CallLog{ID: proxy.NewID("log"), TraceID: proxy.NewID("trace"), ToolName: in.ToolName, UpstreamID: in.UpstreamID, CallerIP: clientIPFromRequest(r), Arguments: in.Arguments, Status: "success", DurationMS: time.Since(start).Milliseconds(), CreatedAt: time.Now()}
	if err != nil {
		log.Status = "error"
		log.ErrorMessage = err.Error()
		_ = s.store.AppendLog(log)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	_ = s.store.AppendLog(log)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListLogs()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleDashboardSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	logs, err := s.store.ListLogs()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	upstreams, err := s.store.ListUpstreams()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	credentials, err := s.store.ListOceanEngineOAuthCredentials()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	toolCounter := map[string]int{}
	ipCounter := map[string]int{}
	var successCalls int
	var errorCalls int
	var totalDuration int64
	for _, item := range logs {
		toolName := strings.TrimSpace(item.ToolName)
		if toolName != "" {
			toolCounter[toolName]++
		}
		callerIP := strings.TrimSpace(item.CallerIP)
		if callerIP != "" {
			ipCounter[callerIP]++
		}
		totalDuration += item.DurationMS
		if strings.EqualFold(item.Status, "success") {
			successCalls++
		} else {
			errorCalls++
		}
	}

	authorizedPlatformsSet := map[string]struct{}{}
	var authorizedAssetCount int
	for _, item := range credentials {
		if !item.Enabled {
			continue
		}
		provider := strings.TrimSpace(item.Provider)
		if provider != "" {
			authorizedPlatformsSet[provider] = struct{}{}
		}
		authorizedAssetCount += len(item.AdvertiserIDs)
	}
	authorizedPlatforms := make([]string, 0, len(authorizedPlatformsSet))
	for provider := range authorizedPlatformsSet {
		authorizedPlatforms = append(authorizedPlatforms, provider)
	}

	summary := model.DashboardSummary{
		TotalCalls:           len(logs),
		SuccessCalls:         successCalls,
		ErrorCalls:           errorCalls,
		TopTools:             topToolStats(toolCounter, 5),
		TopCallerIPs:         topIPStats(ipCounter, 5),
		AuthorizedPlatforms:  authorizedPlatforms,
		AuthorizedAssetCount: authorizedAssetCount,
		ServiceStatuses:      dashboardServiceStatuses(upstreams, credentials),
	}
	if len(logs) > 0 {
		summary.AverageDurationMS = totalDuration / int64(len(logs))
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleAPIKeys(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.ListAPIKeyCredentials()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, items)
	case http.MethodPost:
		var in apiKeyUpsertRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求参数格式不正确"})
			return
		}
		item, err := s.createAPIKeyCredential(in)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, item)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
	}
}

func (s *Server) handleAPIKeyByID(w http.ResponseWriter, r *http.Request) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/api-keys/"), "/")
	if id == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "密钥不存在"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		item, ok, err := s.store.GetAPIKeyCredential(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "密钥不存在"})
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodPatch:
		var in apiKeyUpsertRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求参数格式不正确"})
			return
		}
		item, err := s.updateAPIKeyCredential(id, in)
		if err != nil {
			status := http.StatusBadRequest
			if err.Error() == "密钥不存在" {
				status = http.StatusNotFound
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodDelete:
		if _, ok, err := s.store.GetAPIKeyCredential(id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		} else if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "密钥不存在"})
			return
		}
		if err := s.store.DeleteAPIKeyCredential(id); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
	}
}

func (s *Server) createAPIKeyCredential(in apiKeyUpsertRequest) (model.APIKeyCredential, error) {
	name := strings.TrimSpace(in.Name)
	key := strings.TrimSpace(in.Key)
	scope := strings.TrimSpace(in.Scope)
	if name == "" || key == "" {
		return model.APIKeyCredential{}, fmt.Errorf("密钥名称和密钥内容不能为空")
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return s.store.CreateAPIKeyCredential(model.APIKeyCredential{
		ID:        proxy.NewID("api_key"),
		Name:      name,
		Key:       key,
		KeyPrefix: apiKeyPrefix(key),
		KeyMasked: maskAPIKey(key),
		Scope:     scope,
		Enabled:   enabled,
	})
}

func (s *Server) updateAPIKeyCredential(id string, in apiKeyUpsertRequest) (model.APIKeyCredential, error) {
	current, ok, err := s.store.GetAPIKeyCredential(id)
	if err != nil {
		return model.APIKeyCredential{}, err
	}
	if !ok {
		return model.APIKeyCredential{}, fmt.Errorf("密钥不存在")
	}
	patch := model.APIKeyCredential{
		Name:  strings.TrimSpace(in.Name),
		Key:   strings.TrimSpace(in.Key),
		Scope: strings.TrimSpace(in.Scope),
	}
	if in.Enabled != nil {
		patch.Enabled = *in.Enabled
	} else {
		patch.Enabled = current.Enabled
	}
	if patch.Key != "" {
		patch.KeyPrefix = apiKeyPrefix(patch.Key)
		patch.KeyMasked = maskAPIKey(patch.Key)
	}
	item, ok, err := s.store.UpdateAPIKeyCredential(id, patch)
	if err != nil {
		return model.APIKeyCredential{}, err
	}
	if !ok {
		return model.APIKeyCredential{}, fmt.Errorf("密钥不存在")
	}
	return item, nil
}

func topToolStats(counter map[string]int, limit int) []model.DashboardToolStat {
	stats := make([]model.DashboardToolStat, 0, len(counter))
	for toolName, count := range counter {
		stats = append(stats, model.DashboardToolStat{ToolName: toolName, Count: count})
	}
	for i := 0; i < len(stats); i++ {
		for j := i + 1; j < len(stats); j++ {
			if stats[j].Count > stats[i].Count || (stats[j].Count == stats[i].Count && stats[j].ToolName < stats[i].ToolName) {
				stats[i], stats[j] = stats[j], stats[i]
			}
		}
	}
	if limit > 0 && len(stats) > limit {
		stats = stats[:limit]
	}
	return stats
}

func topIPStats(counter map[string]int, limit int) []model.DashboardIPStat {
	stats := make([]model.DashboardIPStat, 0, len(counter))
	for callerIP, count := range counter {
		stats = append(stats, model.DashboardIPStat{CallerIP: callerIP, Count: count})
	}
	for i := 0; i < len(stats); i++ {
		for j := i + 1; j < len(stats); j++ {
			if stats[j].Count > stats[i].Count || (stats[j].Count == stats[i].Count && stats[j].CallerIP < stats[i].CallerIP) {
				stats[i], stats[j] = stats[j], stats[i]
			}
		}
	}
	if limit > 0 && len(stats) > limit {
		stats = stats[:limit]
	}
	return stats
}

func dashboardServiceStatuses(upstreams []model.UpstreamMCP, credentials []model.OceanEngineOAuthCredential) []model.DashboardServiceStatus {
	statuses := make([]model.DashboardServiceStatus, 0, len(upstreams)+len(credentials))
	for _, item := range upstreams {
		status := "异常"
		desc := "已禁用"
		if item.Enabled {
			status = "正常"
			desc = item.BaseURL
		}
		statuses = append(statuses, model.DashboardServiceStatus{
			Key:         item.ID,
			Label:       firstNonEmpty(strings.TrimSpace(item.Name), strings.TrimSpace(item.ProviderType), item.ID),
			Status:      status,
			Description: desc,
		})
	}
	for _, item := range credentials {
		status := "未授权"
		desc := item.Provider
		if item.Enabled && strings.TrimSpace(item.AccessToken) != "" {
			status = "正常"
			desc = firstNonEmpty(strings.TrimSpace(item.AppID), item.Provider)
		} else if item.Enabled {
			status = "待完成"
		}
		statuses = append(statuses, model.DashboardServiceStatus{
			Key:         item.ID,
			Label:       firstNonEmpty(strings.TrimSpace(item.Provider), item.ID),
			Status:      status,
			Description: desc,
		})
	}
	return statuses
}

func clientIPFromRequest(r *http.Request) string {
	for _, value := range []string{r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Real-IP"), r.RemoteAddr} {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if strings.Contains(value, ",") {
			value = strings.TrimSpace(strings.Split(value, ",")[0])
		}
		if strings.Contains(value, ":") {
			parts := strings.Split(value, ":")
			if len(parts) == 2 {
				value = strings.TrimSpace(parts[0])
			}
		}
		if value != "" {
			return value
		}
	}
	return ""
}

func apiKeyPrefix(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	parts := strings.Split(value, "_")
	if len(parts) >= 2 {
		return parts[0] + "_" + parts[1]
	}
	if len(value) <= 8 {
		return value
	}
	return value[:8]
}

func maskAPIKey(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) <= 8 {
		return value
	}
	return value[:4] + "****" + value[len(value)-4:]
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
