param(
  [string]$AdminBaseUrl = $env:ADMIN_BASE_URL,
  [string]$AdminApiKey = $env:ADMIN_API_KEY,
  [string]$AdMcpUrl = $env:AD_MCP_URL,
  [string]$QianchuanMcpUrl = $env:QIANCHUAN_MCP_URL,
  [string]$AdToolRange = $env:AD_TOOL_RANGE,
  [string]$QianchuanToolRange = $env:QIANCHUAN_TOOL_RANGE,
  [string]$AdNamespace = $env:AD_NAMESPACE,
  [string]$QianchuanNamespace = $env:QIANCHUAN_NAMESPACE,
  [switch]$SkipTest,
  [switch]$SkipSync
)

$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($AdminBaseUrl)) { $AdminBaseUrl = "http://127.0.0.1:8080" }
if ([string]::IsNullOrWhiteSpace($AdminApiKey)) { $AdminApiKey = "admin-secret" }
if ([string]::IsNullOrWhiteSpace($AdNamespace)) { $AdNamespace = "ad" }
if ([string]::IsNullOrWhiteSpace($QianchuanNamespace)) { $QianchuanNamespace = "qianchuan" }

function Assert-RequiredValue {
  param(
    [string]$Name,
    [string]$Value,
    [string]$Help
  )
  if ([string]::IsNullOrWhiteSpace($Value)) {
    Write-Host "[ERROR] Missing $Name" -ForegroundColor Red
    Write-Host "       $Help"
    exit 1
  }
}

function Invoke-AdminJson {
  param(
    [Parameter(Mandatory = $true)][string]$Method,
    [Parameter(Mandatory = $true)][string]$Path,
    [object]$Body
  )

  $headers = @{ "X-API-Key" = $AdminApiKey }
  $uri = $AdminBaseUrl.TrimEnd("/") + $Path
  if ($null -eq $Body) {
    return Invoke-RestMethod -Method $Method -Uri $uri -Headers $headers
  }
  $json = $Body | ConvertTo-Json -Depth 20
  return Invoke-RestMethod -Method $Method -Uri $uri -Headers $headers -ContentType "application/json; charset=utf-8" -Body $json
}

function Register-OceanEngineMcp {
  param(
    [Parameter(Mandatory = $true)][string]$Name,
    [Parameter(Mandatory = $true)][string]$ProviderType,
    [Parameter(Mandatory = $true)][string]$Namespace,
    [Parameter(Mandatory = $true)][string]$BaseUrl,
    [string]$ToolRange
  )

  Write-Host ""
  Write-Host "==> Register $Name" -ForegroundColor Cyan

  $body = [ordered]@{
    name = $Name
    providerType = $ProviderType
    namespace = $Namespace
    baseUrl = $BaseUrl
    authType = "none"
    toolRange = $ToolRange
    enabled = $true
  }

  $created = Invoke-AdminJson -Method "POST" -Path "/admin/upstream-mcps" -Body $body
  Write-Host "[OK] Created: $($created.id) namespace=$($created.namespace)"

  if (-not $SkipTest) {
    Write-Host "==> Test $Name tools/list"
    Invoke-AdminJson -Method "POST" -Path "/admin/upstream-mcps/$($created.id)/test" -Body $null | Out-Null
    Write-Host "[OK] Test passed"
  }

  if (-not $SkipSync) {
    Write-Host "==> Sync $Name tools"
    $tools = Invoke-AdminJson -Method "POST" -Path "/admin/upstream-mcps/$($created.id)/sync-tools" -Body $null
    $count = 0
    if ($tools -is [array]) { $count = $tools.Count } elseif ($null -ne $tools) { $count = 1 }
    Write-Host "[OK] Synced tool count: $count"
  }

  return $created
}

Assert-RequiredValue -Name "AD_MCP_URL" -Value $AdMcpUrl -Help "Set full AD MCP auth URL first. Example: set AD_MCP_URL=https://open.oceanengine.com/..."
Assert-RequiredValue -Name "QIANCHUAN_MCP_URL" -Value $QianchuanMcpUrl -Help "Set full Qianchuan MCP auth URL first. Example: set QIANCHUAN_MCP_URL=https://open.oceanengine.com/qianchuan/mcp?API_KEY=..."

Write-Host "Admin API: $AdminBaseUrl"
Write-Host "AD namespace: $AdNamespace"
Write-Host "Qianchuan namespace: $QianchuanNamespace"

$ad = Register-OceanEngineMcp -Name "OceanEngine AD MCP" -ProviderType "oceanengine_ad" -Namespace $AdNamespace -BaseUrl $AdMcpUrl -ToolRange $AdToolRange
$qianchuan = Register-OceanEngineMcp -Name "OceanEngine Qianchuan MCP" -ProviderType "oceanengine_qianchuan" -Namespace $QianchuanNamespace -BaseUrl $QianchuanMcpUrl -ToolRange $QianchuanToolRange

Write-Host ""
Write-Host "Done. MCP Gateway URL: http://127.0.0.1:8080/mcp" -ForegroundColor Green
Write-Host "Use X-API-Key: mcp-secret in Xiaolongxia. Tool names are prefixed, for example: ad_xxx and qianchuan_xxx."
