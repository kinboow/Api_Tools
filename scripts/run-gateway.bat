@echo off
setlocal
set ROOT_DIR=%~dp0..

set "ADMIN_API_KEY=admin-secret"
set "MCP_API_KEY=mcp-secret"
set "REQUIRE_ADMIN_AUTH=true"
set "ADMIN_LOGIN_USERNAME=admin"
set "ADMIN_LOGIN_PASSWORD=admin123"
set "ADMIN_JWT_SECRET=change-this-local-admin-jwt-secret"
set "ADMIN_JWT_TTL=24h"
set "REQUIRE_MCP_AUTH=true"
set "STORE_DRIVER=mysql"
set "MYSQL_DSN=mcp:mcp_password@tcp(127.0.0.1:3306)/mcp_platform?parseTime=true&charset=utf8mb4&loc=Local"
set "MYSQL_AUTO_MIGRATE=true"
set "REDIS_ADDR=127.0.0.1:6379"
set "REDIS_PASSWORD="
set "REDIS_DB=0"
set "CLICKHOUSE_DSN=http://127.0.0.1:8123?database=mcp_logs"
set "UPSTREAM_TIMEOUT=30s"
set "HTTP_ADDR=:8080"

cd /d "%ROOT_DIR%"
echo Gateway: http://127.0.0.1:8080
go run ./cmd/gateway

endlocal
