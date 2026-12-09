<#
  MES release yig'ish: backend (server.exe), web (dist), shriftlar va skriptlar -> release\ papkasi.
  Ishlatish (repozitoriy ildizidan):  powershell -ExecutionPolicy Bypass -File deploy\build-release.ps1
#>
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$out = Join-Path $root 'release'
$version = (Get-Date -Format 'yyyy.MM.dd-HHmm')

Write-Host "== Web qurilmoqda"
Push-Location (Join-Path $root 'web')
if (-not (Test-Path node_modules)) { npm ci }
npm run build
if ($LASTEXITCODE -ne 0) { throw 'web qurilmadi' }
Pop-Location

Write-Host "== Backend qurilmoqda ($version)"
if (Test-Path $out) { Remove-Item $out -Recurse -Force }
New-Item -ItemType Directory -Path $out | Out-Null
Push-Location (Join-Path $root 'backend')
$env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
go build -trimpath -ldflags "-s -w -X main.version=$version" -o (Join-Path $out 'server.exe') ./cmd/server
if ($LASTEXITCODE -ne 0) { throw 'backend qurilmadi' }
Copy-Item fonts (Join-Path $out 'fonts') -Recurse
Pop-Location

New-Item -ItemType Directory -Path (Join-Path $out 'web') -Force | Out-Null
Copy-Item (Join-Path $root 'web\dist') (Join-Path $out 'web\dist') -Recurse
Copy-Item (Join-Path $root '.env.example') $out
Get-ChildItem $PSScriptRoot -Filter *.ps1 | Where-Object { $_.Name -ne 'build-release.ps1' } | Copy-Item -Destination $out
Copy-Item (Join-Path $root 'docs\JORIY_ETISH.md') $out

Write-Host "== Tayyor: $out"
Get-ChildItem $out | Format-Table Name, Length -AutoSize
