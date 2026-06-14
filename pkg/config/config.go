package config

import (
	"os"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr                        string
	AdminAPIKey                     string
	MCPAPIKey                       string
	RequireAdminAuth                bool
	RequireMCPAuth                  bool
	UpstreamTimeout                 time.Duration
	StoreDriver                     string
	MySQLDSN                        string
	MySQLAutoMigrate                bool
	RedisAddr                       string
	RedisPassword                   string
	RedisDB                         string
	ClickHouseDSN                   string
	OceanEngineTokenRefreshInterval time.Duration
	AdminLoginUsername              string
	AdminLoginPassword              string
	AdminJWTSecret                  string
	AdminJWTTTL                     time.Duration
	DeepSeekBaseURL                 string
	DeepSeekAPIKey                  string
	DeepSeekModel                   string
	DeepSeekSystemPrompt            string
}

func Load() Config {
	adminKey := strings.TrimSpace(os.Getenv("ADMIN_API_KEY"))
	mcpKey := strings.TrimSpace(os.Getenv("MCP_API_KEY"))
	return Config{
		HTTPAddr:                        getenv("HTTP_ADDR", ":8080"),
		AdminAPIKey:                     adminKey,
		MCPAPIKey:                       mcpKey,
		RequireAdminAuth:                parseBool(getenv("REQUIRE_ADMIN_AUTH", boolDefault(adminKey != ""))),
		RequireMCPAuth:                  parseBool(getenv("REQUIRE_MCP_AUTH", boolDefault(mcpKey != ""))),
		UpstreamTimeout:                 parseDuration(getenv("UPSTREAM_TIMEOUT", "30s"), 30*time.Second),
		StoreDriver:                     strings.ToLower(strings.TrimSpace(getenv("STORE_DRIVER", "memory"))),
		MySQLDSN:                        getenv("MYSQL_DSN", "mcp:mcp_password@tcp(127.0.0.1:3306)/mcp_platform?parseTime=true&charset=utf8mb4&loc=Local"),
		MySQLAutoMigrate:                parseBool(getenv("MYSQL_AUTO_MIGRATE", "true")),
		RedisAddr:                       getenv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:                   getenv("REDIS_PASSWORD", ""),
		RedisDB:                         getenv("REDIS_DB", "0"),
		ClickHouseDSN:                   getenv("CLICKHOUSE_DSN", "http://127.0.0.1:8123?database=mcp_logs"),
		OceanEngineTokenRefreshInterval: parseDuration(getenv("OCEANENGINE_TOKEN_REFRESH_INTERVAL", "1h"), time.Hour),
		AdminLoginUsername:              getenv("ADMIN_LOGIN_USERNAME", "admin"),
		AdminLoginPassword:              getenv("ADMIN_LOGIN_PASSWORD", "admin123"),
		AdminJWTSecret:                  getenv("ADMIN_JWT_SECRET", "change-me-admin-jwt-secret"),
		AdminJWTTTL:                     parseDuration(getenv("ADMIN_JWT_TTL", "24h"), 24*time.Hour),
		DeepSeekBaseURL:                 getenv("DEEPSEEK_BASE_URL", "https://api.deepseek.com"),
		DeepSeekAPIKey:                  strings.TrimSpace(getenv("DEEPSEEK_API_KEY", "")),
		DeepSeekModel:                   getenv("DEEPSEEK_MODEL", "deepseek-chat"),
		DeepSeekSystemPrompt:            getenv("DEEPSEEK_SYSTEM_PROMPT", ""),
	}
}

func getenv(key string, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func boolDefault(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func parseBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "y", "on":
		return true
	default:
		return false
	}
}

func parseDuration(v string, fallback time.Duration) time.Duration {
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
