@echo off
setlocal
set ROOT_DIR=%~dp0..

set "MOCK_MCP_ADDR=:18080"

cd /d "%ROOT_DIR%"
echo Mock MCP Server: http://127.0.0.1:18080/mcp
go run ./cmd/mock-mcp

endlocal
