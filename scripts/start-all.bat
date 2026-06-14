@echo off
setlocal enabledelayedexpansion

set "ROOT_DIR=%~dp0.."
set "DEPLOY_DIR=%ROOT_DIR%\deploy"
set "WEB_DIR=%ROOT_DIR%\web\admin-web"

set "ADMIN_API_KEY=admin-secret"
set "MCP_API_KEY=mcp-secret"

where docker >nul 2>nul
if errorlevel 1 (
  echo [ERROR] 未检测到 docker，请先安装并启动 Docker Desktop。
  exit /b 1
)

where go >nul 2>nul
if errorlevel 1 (
  echo [ERROR] 未检测到 go，请先安装 Go。
  exit /b 1
)

echo [1/5] 启动 MySQL / Redis / ClickHouse 依赖服务...
docker compose -f "%DEPLOY_DIR%\docker-compose.deps.yml" up -d
if errorlevel 1 exit /b 1

echo [2/5] 等待 MySQL 就绪...
set "MYSQL_READY=0"
for /l %%i in (1,1,30) do (
  docker compose -f "%DEPLOY_DIR%\docker-compose.deps.yml" exec -T mysql mysqladmin ping -h 127.0.0.1 -uroot -proot_password >nul 2>nul
  if not errorlevel 1 (
    set "MYSQL_READY=1"
    goto mysql_ready
  )
  timeout /t 2 /nobreak >nul
)
:mysql_ready
if not "%MYSQL_READY%"=="1" (
  echo [ERROR] MySQL 未在预期时间内就绪。
  exit /b 1
)

echo [3/5] 启动 Mock MCP Server: http://127.0.0.1:18080/mcp
start "MCP Mock Server" cmd /k ""%ROOT_DIR%\scripts\run-mock.bat""

echo [4/5] 启动 Gateway: http://127.0.0.1:8080
start "MCP Gateway" cmd /k ""%ROOT_DIR%\scripts\run-gateway.bat""

echo [5/5] 启动前端管理台: http://127.0.0.1:5173
if exist "%WEB_DIR%\package.json" (
  start "MCP Admin Web" cmd /k ""%ROOT_DIR%\scripts\run-web.bat""
) else (
  echo [WARN] 未找到前端 package.json，跳过前端启动。
)

echo.
echo ============================================================
echo 一键启动完成
echo.
echo 依赖服务：
echo   MySQL:      127.0.0.1:3306
echo   Redis:      127.0.0.1:6379
echo   ClickHouse: http://127.0.0.1:8123
echo.
echo 应用服务：
echo   Gateway:    http://127.0.0.1:8080
echo   Mock MCP:   http://127.0.0.1:18080/mcp
echo   Admin Web:  http://127.0.0.1:5173
echo.
echo 鉴权信息：
echo   Admin API Key: %ADMIN_API_KEY%
echo   MCP API Key:   %MCP_API_KEY%
echo.
echo 常用测试：
echo   curl http://127.0.0.1:8080/healthz
echo ============================================================
endlocal
