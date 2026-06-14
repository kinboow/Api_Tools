package model

import (
	"time"

	"mcp-platform/pkg/mcpproto"
)

type AuthType string

type AdminPermission string

const (
	AuthNone        AuthType = "none"
	AuthAPIKey      AuthType = "api_key"
	AuthAccessToken AuthType = "access_token"
)

const (
	PermissionAll             AdminPermission = "*"
	PermissionUserRead        AdminPermission = "user:read"
	PermissionUserWrite       AdminPermission = "user:write"
	PermissionRoleRead        AdminPermission = "role:read"
	PermissionRoleWrite       AdminPermission = "role:write"
	PermissionUpstreamRead    AdminPermission = "upstream:read"
	PermissionUpstreamWrite   AdminPermission = "upstream:write"
	PermissionOAuthRead       AdminPermission = "oauth:read"
	PermissionOAuthWrite      AdminPermission = "oauth:write"
	PermissionAdvertisersRead AdminPermission = "advertisers:read"
	PermissionLogsRead        AdminPermission = "logs:read"
	PermissionToolsRead       AdminPermission = "tools:read"
	PermissionToolsSync       AdminPermission = "tools:sync"
	PermissionDashboardRead   AdminPermission = "dashboard:read"
	PermissionAPIKeyRead      AdminPermission = "apikey:read"
	PermissionAPIKeyWrite     AdminPermission = "apikey:write"
)

type UpstreamMCP struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	ProviderType string    `json:"providerType"`
	Namespace    string    `json:"namespace"`
	BaseURL      string    `json:"baseUrl"`
	AuthType     AuthType  `json:"authType"`
	APIKey       string    `json:"apiKey,omitempty"`
	AccessToken  string    `json:"accessToken,omitempty"`
	ToolRange    string    `json:"toolRange,omitempty"`
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type PublishedTool struct {
	Name           string         `json:"name"`
	Description    string         `json:"description,omitempty"`
	InputSchema    map[string]any `json:"inputSchema,omitempty"`
	UpstreamID     string         `json:"upstreamId"`
	Namespace      string         `json:"namespace"`
	OriginToolName string         `json:"originToolName"`
	Enabled        bool           `json:"enabled"`
}

type AdminRole struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Permissions []AdminPermission `json:"permissions"`
	IsSystem    bool              `json:"isSystem"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

type AdminUser struct {
	ID           string            `json:"id"`
	Username     string            `json:"username"`
	Phone        string            `json:"phone"`
	Email        string            `json:"email,omitempty"`
	Password     string            `json:"password,omitempty"`
	PasswordHash string            `json:"-"`
	RoleID       string            `json:"roleId"`
	RoleName     string            `json:"roleName,omitempty"`
	Permissions  []AdminPermission `json:"permissions,omitempty"`
	Enabled      bool              `json:"enabled"`
	LastLoginAt  time.Time         `json:"lastLoginAt,omitempty"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
}

func (t PublishedTool) MCPTool() mcpproto.Tool {
	return mcpproto.Tool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema}
}

type ProxyCallRequest struct {
	UpstreamID     string         `json:"upstreamId"`
	ToolName       string         `json:"toolName"`
	Arguments      map[string]any `json:"arguments,omitempty"`
	RequestContext map[string]any `json:"requestContext,omitempty"`
}

type CallLog struct {
	ID           string         `json:"id"`
	TraceID      string         `json:"traceId"`
	ToolName     string         `json:"toolName"`
	UpstreamID   string         `json:"upstreamId,omitempty"`
	CallerIP     string         `json:"callerIp,omitempty"`
	Arguments    map[string]any `json:"arguments,omitempty"`
	Status       string         `json:"status"`
	ErrorMessage string         `json:"errorMessage,omitempty"`
	DurationMS   int64          `json:"durationMs"`
	CreatedAt    time.Time      `json:"createdAt"`
}

type APIKeyCredential struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Key       string    `json:"key,omitempty"`
	KeyPrefix string    `json:"keyPrefix,omitempty"`
	KeyMasked string    `json:"keyMasked,omitempty"`
	Scope     string    `json:"scope,omitempty"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type DashboardToolStat struct {
	ToolName string `json:"toolName"`
	Count    int    `json:"count"`
}

type DashboardIPStat struct {
	CallerIP string `json:"callerIp"`
	Count    int    `json:"count"`
}

type DashboardServiceStatus struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Status      string `json:"status"`
	Description string `json:"description,omitempty"`
}

type DashboardSummary struct {
	TotalCalls           int                      `json:"totalCalls"`
	SuccessCalls         int                      `json:"successCalls"`
	ErrorCalls           int                      `json:"errorCalls"`
	AverageDurationMS    int64                    `json:"averageDurationMs"`
	TopTools             []DashboardToolStat      `json:"topTools"`
	TopCallerIPs         []DashboardIPStat        `json:"topCallerIps"`
	AuthorizedPlatforms  []string                 `json:"authorizedPlatforms"`
	AuthorizedAssetCount int                      `json:"authorizedAssetCount"`
	ServiceStatuses      []DashboardServiceStatus `json:"serviceStatuses"`
}

type ReportSyncRun struct {
	ID           string    `json:"id"`
	Scope        string    `json:"scope"`
	Status       string    `json:"status"`
	TriggeredBy  string    `json:"triggeredBy,omitempty"`
	StartedAt    time.Time `json:"startedAt"`
	FinishedAt   time.Time `json:"finishedAt,omitempty"`
	SummaryJSON  string    `json:"summaryJson,omitempty"`
	ErrorMessage string    `json:"errorMessage,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type ReportSyncRecord struct {
	ID              string    `json:"id"`
	RunID           string    `json:"runId"`
	Provider        string    `json:"provider"`
	ToolName        string    `json:"toolName"`
	DocPath         string    `json:"docPath"`
	Title           string    `json:"title"`
	RecordType      string    `json:"recordType"`
	EntityKey       string    `json:"entityKey"`
	ParentEntityKey string    `json:"parentEntityKey,omitempty"`
	PayloadJSON     string    `json:"payloadJson,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type ReportSyncRelation struct {
	ID           string    `json:"id"`
	RunID        string    `json:"runId"`
	SourceKey    string    `json:"sourceKey"`
	TargetKey    string    `json:"targetKey"`
	RelationType string    `json:"relationType"`
	MetadataJSON string    `json:"metadataJson,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

type StructuredReportTable struct {
	Name        string    `json:"name"`
	Provider    string    `json:"provider"`
	ToolName    string    `json:"toolName"`
	DocPath     string    `json:"docPath"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type QianchuanCustomReportField struct {
	Field string `json:"field"`
	Name  string `json:"name,omitempty"`
	Kind  string `json:"kind"`
	Unit  int    `json:"unit,omitempty"`
}

type QianchuanCustomReportRow struct {
	ID           string         `json:"id"`
	AdvertiserID int64          `json:"advertiserId"`
	DataTopic    string         `json:"dataTopic"`
	RowHash      string         `json:"rowHash"`
	Values       map[string]any `json:"values"`
	RawJSON      string         `json:"rawJson,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

type MarketingCustomReportField struct {
	Field string `json:"field"`
	Name  string `json:"name,omitempty"`
	Kind  string `json:"kind"`
	Unit  int    `json:"unit,omitempty"`
}

type MarketingCustomReportRow struct {
	ID           string         `json:"id"`
	AdvertiserID int64          `json:"advertiserId"`
	DataTopic    string         `json:"dataTopic"`
	RowHash      string         `json:"rowHash"`
	Values       map[string]any `json:"values"`
	RawJSON      string         `json:"rawJson,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

type FeiyuLeadRow struct {
	ID           string         `json:"id"`
	AdvertiserID int64          `json:"advertiserId"`
	ClueID       string         `json:"clueId"`
	Values       map[string]any `json:"values"`
	RawJSON      string         `json:"rawJson,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

type StructuredReportRow struct {
	ID              string    `json:"id"`
	TableName       string    `json:"tableName"`
	RunID           string    `json:"runId"`
	Provider        string    `json:"provider"`
	ToolName        string    `json:"toolName"`
	DocPath         string    `json:"docPath"`
	Title           string    `json:"title"`
	RecordType      string    `json:"recordType"`
	EntityKey       string    `json:"entityKey"`
	ParentEntityKey string    `json:"parentEntityKey,omitempty"`
	PrimaryID       string    `json:"primaryId,omitempty"`
	PrimaryName     string    `json:"primaryName,omitempty"`
	StatTime        string    `json:"statTime,omitempty"`
	StartTime       string    `json:"startTime,omitempty"`
	EndTime         string    `json:"endTime,omitempty"`
	Status          string    `json:"status,omitempty"`
	Cost            float64   `json:"cost,omitempty"`
	Impressions     int64     `json:"impressions,omitempty"`
	Clicks          int64     `json:"clicks,omitempty"`
	CTR             float64   `json:"ctr,omitempty"`
	RawJSON         string    `json:"rawJson,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}
