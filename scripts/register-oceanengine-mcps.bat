@echo off
setlocal

set SCRIPT_DIR=%~dp0

where powershell >nul 2>nul
if errorlevel 1 (
  echo [ERROR] 未检测到 PowerShell，无法执行注册脚本。
  exit /b 1
)

powershell -NoProfile -ExecutionPolicy Bypass -File "%SCRIPT_DIR%register-oceanengine-mcps.ps1" %*
exit /b %errorlevel%
