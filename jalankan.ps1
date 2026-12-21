# Menjalankan prototipe dari kode sumber. Pakai: .\jalankan.ps1            (ambil pembaruan lalu jalankan)
#                                                .\jalankan.ps1 -TanpaPull  (jalankan tanpa git pull)
param([switch]$TanpaPull)
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw "Go belum terpasang. Unduh di https://go.dev/dl/ lalu buka PowerShell baru." }
if (-not $TanpaPull) { git pull --ff-only }
$versi = (git rev-parse --short HEAD)
Write-Host "Menjalankan versi $versi di http://127.0.0.1:8080 (Ctrl+C untuk berhenti)"
# Skrip ini untuk uji lokal: staging dinyatakan eksplisit karena bawaan APP_ENV kini production.
$env:APP_ENV = "staging"
go run -ldflags "-X main.version=$versi" ./cmd/server
