param([string]$ProjectName='tianbao-migrated',[int]$GatewayPort=13080,[int]$AdminPort=13000,[int]$MinioPort=19001)
$ErrorActionPreference='Stop';Set-Location $PSScriptRoot
if($ProjectName -notmatch '^[a-z0-9][a-z0-9_-]+$'){throw 'Invalid project name'}
foreach($port in @($GatewayPort,$AdminPort,$MinioPort)){if(Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue){throw "Port $port already used. Refusing to alter an existing system."}}
foreach($h in @(Get-Content payload-hashes.json -Raw|ConvertFrom-Json)){if((Get-FileHash -LiteralPath (Join-Path $PSScriptRoot $h.File) -Algorithm SHA256).Hash -ne $h.Hash){throw 'Migration file hash mismatch'}}
$env:MIGRATION_GATEWAY_PORT=$GatewayPort;$env:MIGRATION_ADMIN_PORT=$AdminPort;$env:MIGRATION_MINIO_PORT=$MinioPort
function Dc([string[]]$Arguments){& docker compose --project-name $ProjectName @Arguments;if($LASTEXITCODE -ne 0){throw 'Docker Compose failed'}}
Dc @('config','--quiet');Dc @('build')
$mounts=@('--mount',"type=bind,source=$PSScriptRoot/payload,target=/input,readonly")
foreach($pair in @(@('postgres_data','pgdata'),@('nocobase_storage','storage'),@('minio_data','files'),@('redis_data','redisdata'))){$mounts+=@('--mount',"type=volume,source=$($ProjectName)_$($pair[0]),target=/restore/$($pair[1])")}
& docker run --rm --network none @mounts --entrypoint sh nginx@sha256:583b7f2fce1cdb8da5ad5c39ebd3c33b98b87d493190e548bdee1fa8c619c311 -c 'if [ -n "$(find /restore -mindepth 2 -print -quit)" ]; then echo "Target volume is not empty; refusing overwrite"; exit 1; fi; tar -xzf /input/runtime-volumes.tar.gz -C /restore'
if($LASTEXITCODE -ne 0){throw 'Restore refused or failed. No existing volume is overwritten.'}
Dc @('up','-d')
for($i=0;$i -lt 180;$i++){try{$r=Invoke-WebRequest "http://127.0.0.1:$GatewayPort/api/tianbao-portal" -UseBasicParsing -TimeoutSec 5;if($r.StatusCode -eq 200){Write-Output "Restored: http://127.0.0.1:$GatewayPort/api/tianbao-portal (use existing accounts and passwords)";return}}catch{};Start-Sleep -Seconds 3}
throw 'Restore started but application not ready; inspect docker compose logs.'

