<#
  Zaxira nusxadan bazani tiklash.
  Xavfsiz tekshiruv (mavjud bazaga tegmaydi):  restore.ps1 -File backups\mes_20261027_1200.dump
      -> alohida "mes_restore_check" bazasiga tiklaydi va jadval/yozuvlar sonini ko'rsatadi, so'ng uni o'chiradi.
  Haqiqiy tiklash (ishlayotgan bazani ALMASHTIRADI!):  restore.ps1 -File ... -Replace
      -> MES xizmatini to'xtatadi, joriy bazani "mes_old_<vaqt>" nomiga o'zgartiradi, nusxadan yangi "mes" yaratadi, xizmatni ishga tushiradi.
  PostgreSQL ulanish ma'lumotlari .env dan olinadi.
#>
param([Parameter(Mandatory = $true)][string]$File, [switch]$Replace, [string]$EnvFile = (Join-Path $PSScriptRoot '.env'))
$ErrorActionPreference = 'Stop'
if (-not (Test-Path $File)) { throw "Fayl topilmadi: $File" }
$cfg = @{}
Get-Content $EnvFile | ForEach-Object { if ($_ -match '^\s*([A-Z_]+)\s*=\s*(.*)$') { $cfg[$Matches[1]] = $Matches[2].Trim() } }
$pgBin = (Get-ChildItem 'C:\Program Files\PostgreSQL\*\bin\pg_restore.exe' | Sort-Object FullName | Select-Object -Last 1).DirectoryName
$h = if ($cfg.DB_HOST) { $cfg.DB_HOST } else { 'localhost' }
$p = if ($cfg.DB_PORT) { $cfg.DB_PORT } else { '5432' }
$db = if ($cfg.DB_NAME) { $cfg.DB_NAME } else { 'mes' }
$env:PGPASSWORD = $cfg.DB_PASSWORD
function Psql($sql, $dbname = 'postgres') { & "$pgBin\psql.exe" -h $h -p $p -U $cfg.DB_USER -d $dbname -v ON_ERROR_STOP=1 -At -c $sql }

if (-not $Replace) {
  $chk = 'mes_restore_check'
  Psql "DROP DATABASE IF EXISTS $chk" | Out-Null
  Psql "CREATE DATABASE $chk" | Out-Null
  & "$pgBin\pg_restore.exe" -h $h -p $p -U $cfg.DB_USER -d $chk --no-owner $File
  Write-Host "Tiklandi (tekshiruv bazasi: $chk). Jadvallar soni:" (Psql "SELECT count(*) FROM information_schema.tables WHERE table_schema='public'" $chk)
  foreach ($t in 'users', 'lines', 'products', 'labels', 'runs', 'line_state_events') {
    Write-Host ("  {0,-20} {1}" -f $t, (Psql "SELECT count(*) FROM $t" $chk))
  }
  Psql "DROP DATABASE $chk" | Out-Null
  Write-Host "Tekshiruv bazasi o'chirildi. Nusxa yaroqli."
  return
}

Write-Host "DIQQAT: joriy '$db' bazasi almashtiriladi."
if ((Read-Host "Davom etish uchun 'HA' deb yozing") -ne 'HA') { return }
$stamp = Get-Date -Format 'yyyyMMdd_HHmmss'
sc.exe stop MESServer | Out-Null
Start-Sleep -Seconds 5
Psql "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='$db' AND pid <> pg_backend_pid()" | Out-Null
Psql "ALTER DATABASE $db RENAME TO mes_old_$stamp" | Out-Null
Psql "CREATE DATABASE $db" | Out-Null
& "$pgBin\pg_restore.exe" -h $h -p $p -U $cfg.DB_USER -d $db --no-owner $File
sc.exe start MESServer | Out-Null
Write-Host "Tiklandi. Eski baza 'mes_old_$stamp' nomida saqlandi (kerak bo'lmasa qo'lda o'chiring)."
