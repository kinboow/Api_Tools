package proxy

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"mcp-platform/internal/model"
)

type Repository interface {
	CreateUpstream(in model.UpstreamMCP) (model.UpstreamMCP, error)
	ListUpstreams() ([]model.UpstreamMCP, error)
	GetUpstream(id string) (model.UpstreamMCP, bool, error)
	UpdateUpstream(id string, patch model.UpstreamMCP) (model.UpstreamMCP, bool, error)
	ReplaceTools(upstream model.UpstreamMCP, tools []model.PublishedTool) ([]model.PublishedTool, error)
	ListTools() ([]model.PublishedTool, error)
	ListToolsByUpstream(upstreamID string) ([]model.PublishedTool, error)
	GetTool(name string) (model.PublishedTool, bool, error)
	AppendLog(log model.CallLog) error
	ListLogs() ([]model.CallLog, error)
	CreateAdminRole(in model.AdminRole) (model.AdminRole, error)
	ListAdminRoles() ([]model.AdminRole, error)
	GetAdminRole(id string) (model.AdminRole, bool, error)
	UpdateAdminRole(id string, patch model.AdminRole) (model.AdminRole, bool, error)
	DeleteAdminRole(id string) error
	CreateAdminUser(in model.AdminUser) (model.AdminUser, error)
	ListAdminUsers() ([]model.AdminUser, error)
	GetAdminUser(id string) (model.AdminUser, bool, error)
	GetAdminUserByUsername(username string) (model.AdminUser, bool, error)
	UpdateAdminUser(id string, patch model.AdminUser) (model.AdminUser, bool, error)
	DeleteAdminUser(id string) error
	CountAdminUsers() (int, error)
	TouchAdminUserLastLogin(id string, at time.Time) error
	SaveOceanEngineOAuthCredential(in model.OceanEngineOAuthCredential) (model.OceanEngineOAuthCredential, error)
	ListOceanEngineOAuthCredentials() ([]model.OceanEngineOAuthCredential, error)
	GetOceanEngineOAuthCredential(id string) (model.OceanEngineOAuthCredential, bool, error)
	GetOceanEngineOAuthCredentialByProvider(provider string) (model.OceanEngineOAuthCredential, bool, error)
	UpdateOceanEngineOAuthCredential(id string, patch model.OceanEngineOAuthCredential) (model.OceanEngineOAuthCredential, bool, error)
	CreateAPIKeyCredential(in model.APIKeyCredential) (model.APIKeyCredential, error)
	ListAPIKeyCredentials() ([]model.APIKeyCredential, error)
	GetAPIKeyCredential(id string) (model.APIKeyCredential, bool, error)
	UpdateAPIKeyCredential(id string, patch model.APIKeyCredential) (model.APIKeyCredential, bool, error)
	DeleteAPIKeyCredential(id string) error
	CreateReportSyncRun(in model.ReportSyncRun) (model.ReportSyncRun, error)
	UpdateReportSyncRun(id string, patch model.ReportSyncRun) (model.ReportSyncRun, bool, error)
	GetReportSyncRun(id string) (model.ReportSyncRun, bool, error)
	SaveReportSyncRecord(in model.ReportSyncRecord) (model.ReportSyncRecord, error)
	ListReportSyncRecordsByRun(runID string) ([]model.ReportSyncRecord, error)
	SaveReportSyncRelation(in model.ReportSyncRelation) (model.ReportSyncRelation, error)
	ListReportSyncRelationsByRun(runID string) ([]model.ReportSyncRelation, error)
	SaveStructuredReportTable(in model.StructuredReportTable) (model.StructuredReportTable, error)
	ListStructuredReportTables() ([]model.StructuredReportTable, error)
	SaveStructuredReportRow(in model.StructuredReportRow) (model.StructuredReportRow, error)
	ListStructuredReportRowsByRun(runID string) ([]model.StructuredReportRow, error)
	EnsureQianchuanCustomReportTopic(dataTopic string, fields []model.QianchuanCustomReportField) error
	SaveQianchuanCustomReportRow(in model.QianchuanCustomReportRow) error
	ListQianchuanCustomReportRows(advertiserID int64, dataTopic string, limit int) ([]model.QianchuanCustomReportRow, error)
	EnsureMarketingCustomReportTopic(dataTopic string, fields []model.MarketingCustomReportField) error
	SaveMarketingCustomReportRow(in model.MarketingCustomReportRow) error
	ListMarketingCustomReportRows(advertiserID int64, dataTopic string, limit int) ([]model.MarketingCustomReportRow, error)
	EnsureFeiyuLeadTable() error
	SaveFeiyuLeadRow(in model.FeiyuLeadRow) error
	ListFeiyuLeadRows(advertiserID int64, limit int) ([]model.FeiyuLeadRow, error)
	Close() error
}

type Store struct {
	mu                   sync.RWMutex
	upstreams            map[string]model.UpstreamMCP
	tools                map[string]model.PublishedTool
	logs                 []model.CallLog
	roles                map[string]model.AdminRole
	users                map[string]model.AdminUser
	oceanEngineOAuths    map[string]model.OceanEngineOAuthCredential
	apiKeys              map[string]model.APIKeyCredential
	reportSyncRuns       map[string]model.ReportSyncRun
	reportSyncRecords    map[string]model.ReportSyncRecord
	reportSyncRelations  []model.ReportSyncRelation
	structuredTables     map[string]model.StructuredReportTable
	structuredReportRows map[string]model.StructuredReportRow
	qianchuanRows        map[string]model.QianchuanCustomReportRow
	marketingRows        map[string]model.MarketingCustomReportRow
	feiyuLeadRows        map[string]model.FeiyuLeadRow
}

func NewStore() *Store {
	store := &Store{
		upstreams:            map[string]model.UpstreamMCP{},
		tools:                map[string]model.PublishedTool{},
		logs:                 []model.CallLog{},
		roles:                map[string]model.AdminRole{},
		users:                map[string]model.AdminUser{},
		oceanEngineOAuths:    map[string]model.OceanEngineOAuthCredential{},
		apiKeys:              map[string]model.APIKeyCredential{},
		reportSyncRuns:       map[string]model.ReportSyncRun{},
		reportSyncRecords:    map[string]model.ReportSyncRecord{},
		reportSyncRelations:  []model.ReportSyncRelation{},
		structuredTables:     map[string]model.StructuredReportTable{},
		structuredReportRows: map[string]model.StructuredReportRow{},
		qianchuanRows:        map[string]model.QianchuanCustomReportRow{},
		marketingRows:        map[string]model.MarketingCustomReportRow{},
		feiyuLeadRows:        map[string]model.FeiyuLeadRow{},
	}
	seedDefaultRBAC(store)
	return store
}

func NewID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func NormalizeNamespace(v string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.ReplaceAll(v, "-", "_")
	v = strings.ReplaceAll(v, " ", "_")
	return v
}

func PrepareUpstreamForCreate(in model.UpstreamMCP) model.UpstreamMCP {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("up")
	}
	if in.Namespace == "" {
		in.Namespace = NormalizeNamespace(in.ProviderType)
		if in.Namespace == "" {
			in.Namespace = NormalizeNamespace(in.Name)
		}
	}
	if in.AuthType == "" {
		in.AuthType = model.AuthNone
	}
	in.CreatedAt = now
	in.UpdatedAt = now
	return in
}

func MergeUpstreamPatch(cur model.UpstreamMCP, patch model.UpstreamMCP) model.UpstreamMCP {
	if patch.Name != "" {
		cur.Name = patch.Name
	}
	if patch.ProviderType != "" {
		cur.ProviderType = patch.ProviderType
	}
	if patch.Namespace != "" {
		cur.Namespace = NormalizeNamespace(patch.Namespace)
	}
	if patch.BaseURL != "" {
		cur.BaseURL = patch.BaseURL
	}
	if patch.AuthType != "" {
		cur.AuthType = patch.AuthType
	}
	if patch.APIKey != "" {
		cur.APIKey = patch.APIKey
	}
	if patch.AccessToken != "" {
		cur.AccessToken = patch.AccessToken
	}
	if patch.ToolRange != "" {
		cur.ToolRange = patch.ToolRange
	}
	cur.Enabled = patch.Enabled
	cur.UpdatedAt = time.Now()
	return cur
}

func (s *Store) CreateUpstream(in model.UpstreamMCP) (model.UpstreamMCP, error) {
	in = PrepareUpstreamForCreate(in)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.upstreams[in.ID] = in
	return in, nil
}

func (s *Store) ListUpstreams() ([]model.UpstreamMCP, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.UpstreamMCP, 0, len(s.upstreams))
	for _, v := range s.upstreams {
		items = append(items, v)
	}
	return items, nil
}

func (s *Store) GetUpstream(id string) (model.UpstreamMCP, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.upstreams[id]
	return v, ok, nil
}

func (s *Store) UpdateUpstream(id string, patch model.UpstreamMCP) (model.UpstreamMCP, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.upstreams[id]
	if !ok {
		return model.UpstreamMCP{}, false, nil
	}
	cur = MergeUpstreamPatch(cur, patch)
	s.upstreams[id] = cur
	return cur, true, nil
}

func (s *Store) ReplaceTools(upstream model.UpstreamMCP, tools []model.PublishedTool) ([]model.PublishedTool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, tool := range s.tools {
		if tool.UpstreamID == upstream.ID {
			delete(s.tools, name)
		}
	}
	for _, tool := range tools {
		s.tools[tool.Name] = tool
	}
	return tools, nil
}

func (s *Store) ListTools() ([]model.PublishedTool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.PublishedTool, 0, len(s.tools))
	for _, v := range s.tools {
		if v.Enabled {
			items = append(items, v)
		}
	}
	return items, nil
}

func (s *Store) ListToolsByUpstream(upstreamID string) ([]model.PublishedTool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := []model.PublishedTool{}
	for _, v := range s.tools {
		if v.UpstreamID == upstreamID {
			items = append(items, v)
		}
	}
	return items, nil
}

func (s *Store) GetTool(name string) (model.PublishedTool, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.tools[name]
	return v, ok, nil
}

func (s *Store) AppendLog(log model.CallLog) error {
	if log.ID == "" {
		log.ID = NewID("log")
	}
	if log.TraceID == "" {
		log.TraceID = NewID("trace")
	}
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append([]model.CallLog{log}, s.logs...)
	if len(s.logs) > 1000 {
		s.logs = s.logs[:1000]
	}
	return nil
}

func (s *Store) ListLogs() ([]model.CallLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.CallLog, len(s.logs))
	copy(items, s.logs)
	return items, nil
}

func (s *Store) SaveOceanEngineOAuthCredential(in model.OceanEngineOAuthCredential) (model.OceanEngineOAuthCredential, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("oe_oauth")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	s.mu.Lock()
	defer s.mu.Unlock()
	s.oceanEngineOAuths[in.ID] = in
	return in, nil
}

func (s *Store) ListOceanEngineOAuthCredentials() ([]model.OceanEngineOAuthCredential, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.OceanEngineOAuthCredential, 0, len(s.oceanEngineOAuths))
	for _, v := range s.oceanEngineOAuths {
		items = append(items, v)
	}
	return items, nil
}

func (s *Store) GetOceanEngineOAuthCredential(id string) (model.OceanEngineOAuthCredential, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.oceanEngineOAuths[id]
	return v, ok, nil
}

func (s *Store) GetOceanEngineOAuthCredentialByProvider(provider string) (model.OceanEngineOAuthCredential, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.oceanEngineOAuths {
		if v.Provider == provider && v.Enabled {
			return v, true, nil
		}
	}
	return model.OceanEngineOAuthCredential{}, false, nil
}

func (s *Store) UpdateOceanEngineOAuthCredential(id string, patch model.OceanEngineOAuthCredential) (model.OceanEngineOAuthCredential, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.oceanEngineOAuths[id]
	if !ok {
		return model.OceanEngineOAuthCredential{}, false, nil
	}
	cur = MergeOceanEngineOAuthCredentialPatch(cur, patch)
	s.oceanEngineOAuths[id] = cur
	return cur, true, nil
}

func MergeOceanEngineOAuthCredentialPatch(cur model.OceanEngineOAuthCredential, patch model.OceanEngineOAuthCredential) model.OceanEngineOAuthCredential {
	if patch.Provider != "" {
		cur.Provider = patch.Provider
	}
	if patch.AppID != "" {
		cur.AppID = patch.AppID
	}
	if patch.Secret != "" {
		cur.Secret = patch.Secret
	}
	if patch.RedirectURI != "" {
		cur.RedirectURI = patch.RedirectURI
	}
	if patch.AuthorizationBaseURL != "" {
		cur.AuthorizationBaseURL = patch.AuthorizationBaseURL
	}
	if patch.Scope != "" {
		cur.Scope = patch.Scope
	}
	if patch.MaterialAuth != "" {
		cur.MaterialAuth = patch.MaterialAuth
	}
	if patch.ToolRange != "" {
		cur.ToolRange = patch.ToolRange
	}
	if patch.UpstreamID != "" {
		cur.UpstreamID = patch.UpstreamID
	}
	if patch.AccessToken != "" {
		cur.AccessToken = patch.AccessToken
	}
	if patch.RefreshToken != "" {
		cur.RefreshToken = patch.RefreshToken
	}
	if !patch.AccessTokenExpiresAt.IsZero() {
		cur.AccessTokenExpiresAt = patch.AccessTokenExpiresAt
	}
	if !patch.RefreshTokenExpiresAt.IsZero() {
		cur.RefreshTokenExpiresAt = patch.RefreshTokenExpiresAt
	}
	if patch.AdvertiserIDs != nil {
		cur.AdvertiserIDs = patch.AdvertiserIDs
	}
	if patch.UserInfoJSON != "" {
		cur.UserInfoJSON = patch.UserInfoJSON
	}
	if patch.AuthorizedInfoJSON != "" {
		cur.AuthorizedInfoJSON = patch.AuthorizedInfoJSON
	}
	if !patch.LastRefreshAt.IsZero() {
		cur.LastRefreshAt = patch.LastRefreshAt
	}
	cur.LastRefreshError = patch.LastRefreshError
	cur.Enabled = patch.Enabled
	cur.UpdatedAt = time.Now()
	return cur
}

func (s *Store) CreateAPIKeyCredential(in model.APIKeyCredential) (model.APIKeyCredential, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("api_key")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	s.mu.Lock()
	defer s.mu.Unlock()
	s.apiKeys[in.ID] = in
	return in, nil
}

func (s *Store) ListAPIKeyCredentials() ([]model.APIKeyCredential, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.APIKeyCredential, 0, len(s.apiKeys))
	for _, v := range s.apiKeys {
		items = append(items, v)
	}
	return items, nil
}

func (s *Store) GetAPIKeyCredential(id string) (model.APIKeyCredential, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.apiKeys[id]
	return v, ok, nil
}

func (s *Store) UpdateAPIKeyCredential(id string, patch model.APIKeyCredential) (model.APIKeyCredential, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.apiKeys[id]
	if !ok {
		return model.APIKeyCredential{}, false, nil
	}
	if patch.Name != "" {
		cur.Name = patch.Name
	}
	if patch.Key != "" {
		cur.Key = patch.Key
	}
	if patch.KeyPrefix != "" {
		cur.KeyPrefix = patch.KeyPrefix
	}
	if patch.KeyMasked != "" {
		cur.KeyMasked = patch.KeyMasked
	}
	if patch.Scope != "" {
		cur.Scope = patch.Scope
	}
	cur.Enabled = patch.Enabled
	cur.UpdatedAt = time.Now()
	s.apiKeys[id] = cur
	return cur, true, nil
}

func (s *Store) DeleteAPIKeyCredential(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.apiKeys, id)
	return nil
}

func seedDefaultRBAC(store *Store) {
	now := time.Now()
	roles := []model.AdminRole{
		{
			ID:          "role_super_admin",
			Name:        "超级管理员",
			Description: "拥有系统全部权限",
			Permissions: []model.AdminPermission{model.PermissionAll},
			IsSystem:    true,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          "role_admin",
			Name:        "管理员",
			Description: "日常运营管理权限",
			Permissions: []model.AdminPermission{model.PermissionDashboardRead, model.PermissionUpstreamRead, model.PermissionUpstreamWrite, model.PermissionOAuthRead, model.PermissionOAuthWrite, model.PermissionLogsRead, model.PermissionAdvertisersRead, model.PermissionToolsRead, model.PermissionToolsSync, model.PermissionAPIKeyRead, model.PermissionAPIKeyWrite},
			IsSystem:    true,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          "role_viewer",
			Name:        "只读用户",
			Description: "仅可查看数据",
			Permissions: []model.AdminPermission{model.PermissionDashboardRead, model.PermissionUpstreamRead, model.PermissionOAuthRead, model.PermissionLogsRead, model.PermissionAdvertisersRead, model.PermissionToolsRead, model.PermissionAPIKeyRead},
			IsSystem:    true,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}
	for _, role := range roles {
		store.roles[role.ID] = role
	}
	store.users["user_default_admin"] = materializeAdminUser(model.AdminUser{
		ID:           "user_default_admin",
		Username:     "admin",
		Phone:        "13800000000",
		Email:        "admin@example.com",
		PasswordHash: "$2a$10$4GfD0QbE3kA8M6B7zM2JZeKfWmJ0GQxP0yQz4JY6h0yKfM7zYq6QK",
		RoleID:       "role_super_admin",
		Enabled:      true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, store.roles)
	store.apiKeys["api_key_default"] = model.APIKeyCredential{
		ID:        "api_key_default",
		Name:      "默认接入密钥",
		KeyPrefix: "mkp_live",
		KeyMasked: "mkp_live_xxxx_xxxx_ab12",
		Scope:     "全部 MCP 工具调用",
		Enabled:   true,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func materializeAdminUser(in model.AdminUser, roles map[string]model.AdminRole) model.AdminUser {
	out := in
	if role, ok := roles[in.RoleID]; ok {
		out.RoleName = role.Name
		out.Permissions = append([]model.AdminPermission(nil), role.Permissions...)
	}
	out.Password = ""
	return out
}

func mergeAdminRolePatch(cur model.AdminRole, patch model.AdminRole) model.AdminRole {
	if patch.Name != "" {
		cur.Name = patch.Name
	}
	if patch.Description != "" {
		cur.Description = patch.Description
	}
	if patch.Permissions != nil {
		cur.Permissions = append([]model.AdminPermission(nil), patch.Permissions...)
	}
	cur.IsSystem = patch.IsSystem || cur.IsSystem
	cur.UpdatedAt = time.Now()
	return cur
}

func mergeAdminUserPatch(cur model.AdminUser, patch model.AdminUser) model.AdminUser {
	if patch.Username != "" {
		cur.Username = patch.Username
	}
	if patch.Phone != "" {
		cur.Phone = patch.Phone
	}
	if patch.Email != "" {
		cur.Email = patch.Email
	}
	if patch.PasswordHash != "" {
		cur.PasswordHash = patch.PasswordHash
	}
	if patch.RoleID != "" {
		cur.RoleID = patch.RoleID
	}
	cur.Enabled = patch.Enabled
	if !patch.LastLoginAt.IsZero() {
		cur.LastLoginAt = patch.LastLoginAt
	}
	cur.UpdatedAt = time.Now()
	return cur
}

func (s *Store) CreateAdminRole(in model.AdminRole) (model.AdminRole, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("role")
	}
	in.CreatedAt = now
	in.UpdatedAt = now
	in.Permissions = append([]model.AdminPermission(nil), in.Permissions...)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roles[in.ID] = in
	return in, nil
}

func (s *Store) ListAdminRoles() ([]model.AdminRole, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.AdminRole, 0, len(s.roles))
	for _, v := range s.roles {
		v.Permissions = append([]model.AdminPermission(nil), v.Permissions...)
		items = append(items, v)
	}
	return items, nil
}

func (s *Store) GetAdminRole(id string) (model.AdminRole, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.roles[id]
	if !ok {
		return model.AdminRole{}, false, nil
	}
	v.Permissions = append([]model.AdminPermission(nil), v.Permissions...)
	return v, true, nil
}

func (s *Store) UpdateAdminRole(id string, patch model.AdminRole) (model.AdminRole, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.roles[id]
	if !ok {
		return model.AdminRole{}, false, nil
	}
	cur = mergeAdminRolePatch(cur, patch)
	s.roles[id] = cur
	return cur, true, nil
}

func (s *Store) DeleteAdminRole(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.roles, id)
	return nil
}

func (s *Store) CreateAdminUser(in model.AdminUser) (model.AdminUser, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("user")
	}
	in.CreatedAt = now
	in.UpdatedAt = now
	s.mu.Lock()
	defer s.mu.Unlock()
	in = materializeAdminUser(in, s.roles)
	s.users[in.ID] = in
	return in, nil
}

func (s *Store) ListAdminUsers() ([]model.AdminUser, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.AdminUser, 0, len(s.users))
	for _, v := range s.users {
		items = append(items, materializeAdminUser(v, s.roles))
	}
	return items, nil
}

func (s *Store) GetAdminUser(id string) (model.AdminUser, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.users[id]
	if !ok {
		return model.AdminUser{}, false, nil
	}
	return materializeAdminUser(v, s.roles), true, nil
}

func (s *Store) GetAdminUserByUsername(username string) (model.AdminUser, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.users {
		if strings.EqualFold(strings.TrimSpace(v.Username), strings.TrimSpace(username)) {
			return materializeAdminUser(v, s.roles), true, nil
		}
	}
	return model.AdminUser{}, false, nil
}

func (s *Store) UpdateAdminUser(id string, patch model.AdminUser) (model.AdminUser, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.users[id]
	if !ok {
		return model.AdminUser{}, false, nil
	}
	cur = mergeAdminUserPatch(cur, patch)
	cur = materializeAdminUser(cur, s.roles)
	s.users[id] = cur
	return cur, true, nil
}

func (s *Store) DeleteAdminUser(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.users, id)
	return nil
}

func (s *Store) CountAdminUsers() (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users), nil
}

func (s *Store) TouchAdminUserLastLogin(id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.users[id]
	if !ok {
		return nil
	}
	cur.LastLoginAt = at
	cur.UpdatedAt = time.Now()
	s.users[id] = cur
	return nil
}

func (s *Store) Close() error { return nil }
