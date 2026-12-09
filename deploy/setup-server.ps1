<#
  Server kompyuterini sozlash (ADMINISTRATOR sifatida ishga tushiring). Har qadam oldidan nima qilinishi ko'rsatiladi.
    1) Windows Firewall: MES portiga faqat lokal tarmoqdan kirish
    2) Uyqu / gibernatsiya o'chiriladi (tarmoq ulangan holatda)
    3) Windows Update avtomatik qayta yuklashi o'chiriladi (faol soatlar: 06:00-23:00)
    4) Vaqt sinxronizatsiyasi (W32Time) yoqiladi va tekshiriladi
    5) Zaxira papkalari yaratiladi
  Ishlatish:  powershell -ExecutionPolicy Bypass -File setup-server.ps1 [-Port 8080] [-BackupDir D:\mes-backups]
#>
param([int]$Port = 8080, [string]$BackupDir = 'D:\mes-backups')
$ErrorActionPreference = 'Stop'
if (-not ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
  throw 'Administrator sifatida ishga tushiring.'
}

Write-Host "1) Firewall: TCP $Port faqat lokal tarmoq (LocalSubnet)"
if (-not (Get-NetFirewallRule -DisplayName 'MES server' -ErrorAction SilentlyContinue)) {
  New-NetFirewallRule -DisplayName 'MES server' -Direction Inbound -Protocol TCP -LocalPort $Port -RemoteAddress LocalSubnet -Action Allow -Profile Any | Out-Null
}

Write-Host "2) Uyqu va gibernatsiya o'chirilmoqda"
powercfg /change standby-timeout-ac 0
powercfg /change hibernate-timeout-ac 0
powercfg /change monitor-timeout-ac 30
powercfg /hibernate off

Write-Host "3) Windows Update: avtomatik qayta yuklash o'chirilmoqda, faol soatlar 06:00-23:00"
$wu = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU'
New-Item -Path $wu -Force | Out-Null
Set-ItemProperty -Path $wu -Name NoAutoRebootWithLoggedOnUsers -Value 1 -Type DWord
$ux = 'HKLM:\SOFTWARE\Microsoft\WindowsUpdate\UX\Settings'
New-Item -Path $ux -Force | Out-Null
Set-ItemProperty -Path $ux -Name ActiveHoursStart -Value 6 -Type DWord
Set-ItemProperty -Path $ux -Name ActiveHoursEnd -Value 23 -Type DWord

Write-Host "4) Vaqt sinxronizatsiyasi"
Set-Service w32time -StartupType Automatic
Start-Service w32time -ErrorAction SilentlyContinue
w32tm /resync /force 2>&1 | Out-Host
w32tm /query /status | Out-Host

Write-Host "5) Zaxira papkalari: $BackupDir"
New-Item -ItemType Directory -Path $BackupDir -Force | Out-Null
Write-Host "Tayyor. Keyin: .env ni to'ldiring va  server.exe install  ->  server.exe start"
