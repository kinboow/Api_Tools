@echo off
setlocal
set WEB_DIR=%~dp0..\web\admin-web

cd /d "%WEB_DIR%"
echo Admin Web: http://127.0.0.1:5173

where pnpm >nul 2>nul
if not errorlevel 1 (
  pnpm install
  pnpm dev
  exit /b %errorlevel%
)

where npm >nul 2>nul
if errorlevel 1 (
  echo [ERROR] 未检测到 pnpm 或 npm，请先安装 Node.js。
  exit /b 1
)

npm install
npm run dev

endlocal
