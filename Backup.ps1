$ErrorActionPreference='Stop';Set-Location $PSScriptRoot
$stamp=Get-Date -Format yyyyMMdd-HHmmss
$dir=Join-Path $PSScriptRoot "private/backups/$stamp";New-Item -ItemType Directory -Path $dir -Force|Out-Null
docker compose stop app gateway
if($LASTEXITCODE -ne 0){throw 'Cannot suspend writes'}
try{
 docker compose exec -T postgres pg_dump -U tianbao -d tianbao -f /tmp/tianbao-backup.sql
 if($LASTEXITCODE -ne 0){throw 'Database backup failed'}
 docker compose cp postgres:/tmp/tianbao-backup.sql "$dir/database.sql"
 if($LASTEXITCODE -ne 0){throw 'Copy backup failed'}
 docker compose run --rm --no-deps archive -c "tar -czf /backups/$stamp/files-storage.tar.gz -C /snapshot storage files"
 if($LASTEXITCODE -ne 0){throw 'File archive failed'}
 Copy-Item '.env' "$dir/.env"
 Get-ChildItem -LiteralPath $dir -File|Get-FileHash -Algorithm SHA256|Select-Object @{n='File';e={Split-Path $_.Path -Leaf}},Hash|ConvertTo-Json|Set-Content "$dir/hashes.json" -Encoding UTF8
 Write-Output "Backup complete: $dir (contains secrets; keep private)"
}finally{docker compose start app gateway}
