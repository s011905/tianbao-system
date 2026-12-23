$ErrorActionPreference='Stop';Set-Location (Split-Path $PSScriptRoot -Parent)
docker compose cp scripts/acceptance.cjs app:/tmp/tianbao-acceptance.cjs
if($LASTEXITCODE -ne 0){throw 'Copy test failed'}
docker compose exec -T app node /tmp/tianbao-acceptance.cjs
if($LASTEXITCODE -ne 0){throw 'Acceptance failed. Fixtures may have been created; inspect output before cleanup.'}
New-Item -ItemType Directory -Force private/evidence|Out-Null
docker compose cp app:/app/nocobase/storage/tianbao-guard/acceptance.json private/evidence/acceptance.json
if($LASTEXITCODE -ne 0){throw 'Copy report failed'}
