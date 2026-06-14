@echo off
setlocal
set ROOT_DIR=%~dp0..
set DEPLOY_DIR=%ROOT_DIR%\deploy

echo 停止 Docker 依赖服务...
docker compose -f "%DEPLOY_DIR%\docker-compose.deps.yml" down

echo 已停止依赖服务。前端、Gateway、Mock MCP 请关闭对应命令行窗口。
endlocal
