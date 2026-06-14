package main

import (
	"context"
	"log"
	"net/http"

	"mcp-platform/internal/admin"
	"mcp-platform/internal/ai"
	"mcp-platform/internal/gateway"
	"mcp-platform/internal/localtools"
	"mcp-platform/internal/proxy"
	"mcp-platform/pkg/config"
	"mcp-platform/pkg/middleware"
)

func main() {
	cfg := config.Load()
	store, err := newRepository(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	client := proxy.NewClient(cfg.UpstreamTimeout)
	docsRoot := "API文档归档/API文档归档"
	localService, err := localtools.NewService(docsRoot, store, cfg.UpstreamTimeout)
	if err != nil {
		log.Fatal(err)
	}

	root := http.NewServeMux()
	root.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	mcpMux := http.NewServeMux()
	gateway.NewServer(store, localService).Register(mcpMux)
	root.Handle("/mcp", middleware.APIKeyAuth(mcpMux, middleware.APIKeyAuthConfig{Required: cfg.RequireMCPAuth, APIKey: cfg.MCPAPIKey}))

	adminMux := http.NewServeMux()
	aiService := ai.NewService(ai.Config{
		BaseURL:      cfg.DeepSeekBaseURL,
		APIKey:       cfg.DeepSeekAPIKey,
		Model:        cfg.DeepSeekModel,
		Timeout:      cfg.UpstreamTimeout,
		SystemPrompt: cfg.DeepSeekSystemPrompt,
	}, store)
	// DeepSeek Chat 的工具调用通过 MCP 协议走自身的 /mcp 端点，
	// 这样每次 AI 工具调用都会经过 API Key 鉴权和 IP 日志记录。
	mcpEndpoint := "http://127.0.0.1" + cfg.HTTPAddr + "/mcp"
	mcpClientCfg := admin.MCPClientConfig{
		Endpoint: mcpEndpoint,
		APIKey:   cfg.MCPAPIKey,
		Timeout:  cfg.UpstreamTimeout,
	}
	adminServer := admin.NewServer(store, client, localService, aiService, docsRoot, mcpClientCfg)
	adminServer.Register(adminMux)
	adminServer.RegisterPublic(root)
	authConfig := admin.AuthConfig{Username: cfg.AdminLoginUsername, Password: cfg.AdminLoginPassword, JWTSecret: cfg.AdminJWTSecret, TokenTTL: cfg.AdminJWTTTL, RequireAuth: cfg.RequireAdminAuth, APIKey: cfg.AdminAPIKey}
	adminServer.RegisterAuthPublic(root, authConfig)
	adminServer.StartOceanEngineTokenRefresher(context.Background(), cfg.OceanEngineTokenRefreshInterval)
	root.Handle("/admin/", admin.AdminAuthMiddleware(adminMux, authConfig))
	root.Handle("/internal/", admin.AdminAuthMiddleware(adminMux, authConfig))

	log.Printf("mcp platform gateway listening on %s, store=%s", cfg.HTTPAddr, cfg.StoreDriver)
	if err := http.ListenAndServe(cfg.HTTPAddr, withCORS(root)); err != nil {
		log.Fatal(err)
	}
}

func newRepository(cfg config.Config) (proxy.Repository, error) {
	switch cfg.StoreDriver {
	case "mysql":
		return proxy.NewMySQLStore(cfg.MySQLDSN, cfg.MySQLAutoMigrate)
	default:
		return proxy.NewStore(), nil
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, Mcp-Session-Id")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
