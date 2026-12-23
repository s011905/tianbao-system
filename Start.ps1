[CmdletBinding()]
param([string]$ProjectName='tianbao-standalone',[int]$GatewayPort=13080,[int]$AdminPort=13000,[string]$PublicHost='')
$ErrorActionPreference='Stop';Set-Location $PSScriptRoot
function Docker([string[]]$Arguments){& docker.exe @Arguments;if($LASTEXITCODE -ne 0){throw ('Docker command failed: '+($Arguments -join ' '))}}
Docker @('version','--format','{{.Server.Version}}')
if(!(Test-Path '.env')){
 if($ProjectName -notmatch '^[a-z0-9][a-z0-9_-]+$'){throw 'Invalid project name'}
 foreach($port in @($GatewayPort,$AdminPort)){if(Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue){throw "Port $port is occupied; choose another port"}}
 function Secret{ $bytes=New-Object byte[] 24;$rng=[Security.Cryptography.RandomNumberGenerator]::Create();try{$rng.GetBytes($bytes)}finally{$rng.Dispose()};return ([BitConverter]::ToString($bytes)).Replace('-','').ToLowerInvariant() }
 $password='A9!'+(Secret)
 $lines=@("PROJECT_NAME=$ProjectName","GATEWAY_PORT=$GatewayPort","ADMIN_PORT=$AdminPort","PUBLIC_HOST=$PublicHost","PG_PASSWORD=$(Secret)","REDIS_PASSWORD=$(Secret)","APP_KEY=$(Secret)","MINIO_USER=tianbao","MINIO_PASSWORD=$(Secret)","ADMIN_USERNAME=admin","ADMIN_PASSWORD=$password","ADMIN_EMAIL=admin@example.invalid")
 [IO.File]::WriteAllLines((Join-Path $PSScriptRoot '.env'),$lines,[Text.UTF8Encoding]::new($false))
 Write-Output 'Generated local .env. Read ADMIN_USERNAME / ADMIN_PASSWORD locally; never upload this file.'
}
$config=@{};foreach($line in Get-Content '.env'){if($line -match '^([^#=]+)=(.*)$'){$config[$matches[1]]=$matches[2]}}
if($ProjectName -ne 'tianbao-standalone' -and $config.PROJECT_NAME -ne $ProjectName){throw 'Existing .env uses another project. Do not reuse production configuration.'}
New-Item -ItemType Directory -Force 'private'|Out-Null
$hostName=$config.PUBLIC_HOST;if($hostName -and $hostName -notmatch '^(?=.{1,253}$)[a-zA-Z0-9]+(?:[a-zA-Z0-9.-]*[a-zA-Z0-9])$'){throw 'PUBLIC_HOST must be a hostname without protocol or path'}
if(!$hostName){$hostName='public-host-not-configured.invalid'}
$nginx=(Get-Content 'gateway/nginx.conf.template' -Raw).Replace('PUBLIC_HOST_REPLACE_BEFORE_DEPLOY',$hostName)
[IO.File]::WriteAllText((Join-Path $PSScriptRoot 'private/nginx.conf'),$nginx,[Text.UTF8Encoding]::new($false))
Docker @('compose','config','--quiet');Docker @('compose','up','-d','--build','postgres','redis','minio','app')
function Ready{
 for($i=0;$i -lt 180;$i++){try{$r=Invoke-WebRequest "http://127.0.0.1:$($config.ADMIN_PORT)/api/auth:check" -UseBasicParsing -TimeoutSec 5;if($r.StatusCode -eq 200){return}}catch{if($_.Exception.Response -and [int]$_.Exception.Response.StatusCode -eq 401){return}};Start-Sleep -Seconds 3}
 throw 'Application did not become ready. Run docker compose logs --tail 100 app.'
}
Ready
Docker @('compose','exec','-T','app','yarn','pm','enable','@nocobase/plugin-action-export')
Ready
Docker @('compose','exec','-T','app','node','/opt/tianbao/initialize.cjs')
Docker @('compose','exec','-T','app','yarn','pm','enable','@local/plugin-tianbao-guard')
Docker @('compose','restart','app');Ready
Docker @('compose','up','-d','gateway');Docker @('compose','exec','-T','gateway','nginx','-t')
$r=Invoke-WebRequest "http://127.0.0.1:$($config.GATEWAY_PORT)/api/tianbao-portal" -UseBasicParsing -TimeoutSec 15
if($r.Content -notmatch 'userForm'){throw 'Business portal verification failed'}
Write-Output "Ready: http://127.0.0.1:$($config.GATEWAY_PORT)/api/tianbao-portal"
Write-Output 'Accounts are created by the administrator. Existing initial credentials do not reset an existing account password.'
