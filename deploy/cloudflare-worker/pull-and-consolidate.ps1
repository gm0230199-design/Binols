# Descarga contribuciones verificadas desde tu Cloudflare Worker KV hacia tu PC local,
# las procesa offline en binols-hub (con defensa bizantina + firma Ed25519) y limpia las procesadas de KV.
#
# Uso:
#   powershell -NoProfile -ExecutionPolicy Bypass -File .\pull-and-consolidate.ps1 `
#     -WorkerUrl "https://binols-hub.<tu-subdominio>.workers.dev" `
#     -AdminToken "<TU_ADMIN_TOKEN>" [-PruneAfterSave]
param(
  [Parameter(Mandatory=$true)][string]$WorkerUrl,
  [Parameter(Mandatory=$true)][string]$AdminToken,
  [string]$OutDir = "$PSScriptRoot\inbox_dump",
  [switch]$PruneAfterSave
)

$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$base = $WorkerUrl.TrimEnd('/')
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

$headers = @{ Authorization = "Bearer $AdminToken" }
$cursor = $null
$allKeys = @()
$saved = 0

do {
  $u = "$base/v1/admin/inbox?body=1&limit=50"
  if ($cursor) { $u += "&cursor=$([uri]::EscapeDataString($cursor))" }
  $resp = Invoke-RestMethod -Uri $u -Headers $headers -Method Get
  foreach ($it in $resp.items) {
    $safeName = ($it.key -replace '[^a-zA-Z0-9._-]','_') + ".json"
    [System.IO.File]::WriteAllText((Join-Path $OutDir $safeName), $it.payload_raw, [System.Text.UTF8Encoding]::new($false))
    $allKeys += $it.key
    $saved++
  }
  $cursor = if ($resp.list_complete) { $null } else { $resp.cursor }
} while ($cursor)

Write-Output "Descargadas $saved contribuciones en $OutDir"

if ($PruneAfterSave -and $allKeys.Count -gt 0) {
  $delBody = @{ keys = $allKeys } | ConvertTo-Json -Compress
  $delResp = Invoke-RestMethod -Uri "$base/v1/admin/inbox" -Headers $headers -Method Delete -ContentType 'application/json' -Body $delBody
  Write-Output "Eliminadas de KV: $($delResp.deleted)"
}
