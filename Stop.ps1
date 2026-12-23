$ErrorActionPreference='Stop';Set-Location $PSScriptRoot
docker compose stop
if($LASTEXITCODE -ne 0){throw 'Stop failed'}
Write-Output 'Stopped. Persistent data volumes retained.'
