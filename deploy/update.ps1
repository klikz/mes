<#
  Yangi versiyaga o'tish: yangi release papkasidan (shu skript turgan joydan) o'rnatilgan MES ga nusxalaydi.
  Ishlatish (ADMINISTRATOR):  update.ps1 -Target C:\MES
  Tartib: xizmatni to'xtatadi -> eski server.exe/web zaxiraga (old\) -> yangisini qo'yadi -> xizmatni ishga tushiradi.
  .env, uploads, backups, logs tegilmaydi. Bazaga migratsiyalar server ishga tushganda avtomatik qo'llanadi.
#>
param([Parameter(Mandatory = $true)][string]$Target)
$ErrorActionPreference = 'Stop'
$src = $PSScriptRoot
if (-not (Test-Path (Join-Path $src 'server.exe'))) { throw "server.exe $src ichida yo'q" }
sc.exe stop MESServer | Out-Null
Start-Sleep -Seconds 4
$old = Join-Path $Target ('old\' + (Get-Date -Format 'yyyyMMdd_HHmmss'))
New-Item -ItemType Directory -Path $old -Force | Out-Null
foreach ($n in 'server.exe', 'web', 'fonts') { if (Test-Path (Join-Path $Target $n)) { Move-Item (Join-Path $Target $n) $old } }
foreach ($n in 'server.exe', 'web', 'fonts') { Copy-Item (Join-Path $src $n) $Target -Recurse -Force }
sc.exe start MESServer | Out-Null
Start-Sleep -Seconds 5
try { (Invoke-RestMethod http://localhost:8080/api/health) | Out-Host } catch { Write-Warning "Health javob bermadi: logs\mes.log ni ko'ring. Qaytarish: $old dagi fayllarni joyiga qo'ying." }
