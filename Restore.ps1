[CmdletBinding(SupportsShouldProcess=$true,ConfirmImpact='High')]
param([Parameter(Mandatory)][string]$BackupDirectory)
$ErrorActionPreference='Stop';Set-Location $PSScriptRoot
$dir=(Resolve-Path -LiteralPath $BackupDirectory).Path
foreach($n in @('database.sql','files-storage.tar.gz','.env','hashes.json')){if(!(Test-Path (Join-Path $dir $n))){throw "Missing $n"}}
foreach($item in @(Get-Content (Join-Path $dir 'hashes.json') -Raw|ConvertFrom-Json)){if((Get-FileHash (Join-Path $dir $item.File) -Algorithm SHA256).Hash -ne $item.Hash){throw 'Backup checksum mismatch'}}
$a=(Get-Content '.env'|Where-Object {$_ -match '^APP_KEY='});$b=(Get-Content (Join-Path $dir '.env')|Where-Object {$_ -match '^APP_KEY='});if($a -ne $b){throw 'APP_KEY differs. Restore into an isolated new project configured with backup credentials first.'}
if(!$PSCmdlet.ShouldProcess($PSScriptRoot,'REPLACE current database, attachment and application storage from backup')){return}
docker compose stop app gateway
try{
 docker compose cp (Join-Path $dir 'database.sql') postgres:/tmp/tianbao-restore.sql
 if($LASTEXITCODE -ne 0){throw 'Copy failed'}
 docker compose exec -T postgres dropdb -U tianbao --force --if-exists tianbao
 if($LASTEXITCODE -ne 0){throw 'Database reset failed'}
 docker compose exec -T postgres createdb -U tianbao tianbao
 if($LASTEXITCODE -ne 0){throw 'Database create failed'}
 docker compose exec -T postgres psql -U tianbao -d tianbao -v ON_ERROR_STOP=1 -f /tmp/tianbao-restore.sql
 if($LASTEXITCODE -ne 0){throw 'Database restore failed; leave stopped'}
 $stage=Join-Path $PSScriptRoot 'private/backups/restore-input';New-Item -ItemType Directory -Force $stage|Out-Null
 Copy-Item (Join-Path $dir 'files-storage.tar.gz') (Join-Path $stage 'files-storage.tar.gz')
 docker compose run --rm --no-deps archive -c 'find /snapshot/storage /snapshot/files -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +; tar -xzf /backups/restore-input/files-storage.tar.gz -C /snapshot'
 if($LASTEXITCODE -ne 0){throw 'File restore failed; leave stopped'}
 docker compose start app gateway
 Write-Output 'Restore completed. Validate login, records, schema version and file hashes.'
}catch{throw ('Restore incomplete. App remains stopped. '+$_.Exception.Message)}
