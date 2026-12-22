# irm https://raw.githubusercontent.com/maxvbur/lombada/main/install.ps1 | iex
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$tmp = Join-Path $env:TEMP 'lombada-instalar.exe'
Invoke-WebRequest 'https://github.com/maxvbur/lombada/releases/latest/download/lombada-windows-amd64.exe' -OutFile $tmp -UseBasicParsing
try { & $tmp instala } finally { Remove-Item $tmp -ErrorAction SilentlyContinue }
