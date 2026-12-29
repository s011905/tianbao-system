$ErrorActionPreference='Stop'
Set-Location -LiteralPath $PSScriptRoot
if(-not(Test-Path -LiteralPath '.env')){throw '尚未生成本机配置。'}
docker compose --env-file .env stop
if($LASTEXITCODE -ne 0){throw '停止失败。'}
Write-Host '已停止；数据卷仍保留。'
