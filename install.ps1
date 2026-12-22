# irm https://raw.githubusercontent.com/maxvbur/buk/main/install.ps1 | iex
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$tmp = Join-Path $env:TEMP 'buk-instalar.exe'
Write-Host 'baixando o buk, uns 10 MB...'
Invoke-WebRequest 'https://github.com/maxvbur/buk/releases/latest/download/buk-windows-amd64.exe' -OutFile $tmp -UseBasicParsing
try { & $tmp instala } finally { Remove-Item $tmp -ErrorAction SilentlyContinue }
