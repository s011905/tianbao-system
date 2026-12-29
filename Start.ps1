param(
    [ValidateRange(1024,65535)][int]$LocalPort=13080,
    [ValidatePattern('^[a-z0-9][a-z0-9_-]{0,47}$')][string]$ProjectName='tianbao-lite',
    [switch]$BuildFromSource
)
$ErrorActionPreference='Stop'
Set-Location -LiteralPath $PSScriptRoot
function Invoke-Docker([string[]]$DockerArguments){
    & docker @DockerArguments
    if($LASTEXITCODE -ne 0){throw ('Docker命令失败：'+($DockerArguments -join ' '))}
}
if(-not(Get-Command docker -ErrorAction SilentlyContinue)){throw '请先安装并启动官方 Docker Desktop。'}
$engine=& docker info --format '{{.OSType}}' 2>$null
if($LASTEXITCODE -ne 0 -or $engine -ne 'linux'){throw '请启动 Docker Desktop，并切换到 Linux containers 模式。'}
Invoke-Docker -DockerArguments @('compose','version')
if(Test-Path -LiteralPath 'MANIFEST.json'){
    $manifest=Get-Content -LiteralPath 'MANIFEST.json' -Raw -Encoding UTF8|ConvertFrom-Json
    foreach($item in $manifest.files){
        $full=[IO.Path]::GetFullPath((Join-Path $PSScriptRoot $item.path))
        if(-not $full.StartsWith($PSScriptRoot+[IO.Path]::DirectorySeparatorChar,[StringComparison]::OrdinalIgnoreCase)){throw '文件清单包含不合法路径。'}
        if(-not(Test-Path -LiteralPath $full) -or (Get-FileHash -LiteralPath $full -Algorithm SHA256).Hash -ne $item.sha256){throw ('文件校验失败：'+$item.path)}
    }
}
if(-not(Test-Path -LiteralPath '.env')){
    $existingVolumes=@(& docker volume ls --format '{{.Name}}')
    if($LASTEXITCODE -ne 0){throw '无法检查现有数据卷。'}
    if($existingVolumes -contains ($ProjectName+'_data')){throw '检测到同名已有数据卷，但缺少.env。请找回原配置，或使用另一个ProjectName；不会重置旧账号。'}
    $random=New-Object byte[] 32
    $rng=[Security.Cryptography.RandomNumberGenerator]::Create()
    try{$rng.GetBytes($random)}finally{$rng.Dispose()}
    $password='Tb9'+([BitConverter]::ToString($random).Replace('-','').ToLowerInvariant())
    $lines=@("ADMIN_PASSWORD=$password","COMPOSE_PROJECT_NAME=$ProjectName",'APP_IMAGE=tianbao-lite:2.0.0',"LOCAL_PORT=$LocalPort",'PUBLIC_ORIGIN=','ALLOWED_EXTENSIONS=')
    [IO.File]::WriteAllLines((Join-Path $PSScriptRoot '.env'),$lines,(New-Object Text.UTF8Encoding($false)))
    if($env:OS -eq 'Windows_NT'){
        $identity=[Security.Principal.WindowsIdentity]::GetCurrent().Name
        & icacls (Join-Path $PSScriptRoot '.env') /inheritance:r /grant:r "${identity}:F" '*S-1-5-18:F' '*S-1-5-32-544:F' *> $null
        if($LASTEXITCODE -ne 0){throw '.env已生成，但私密访问权限设置失败，请检查文件ACL后重试。'}
    }
}
$settings=@{}
foreach($line in Get-Content -LiteralPath '.env'){
    if($line -match '^([A-Z_]+)=(.*)$'){$settings[$Matches[1]]=$Matches[2]}
}
if(-not $settings['ADMIN_PASSWORD'] -or $settings['ADMIN_PASSWORD'].Length -lt 12){throw '.env中的管理员初始化密码无效。'}
if($settings['COMPOSE_PROJECT_NAME'] -notmatch '^[a-z0-9][a-z0-9_-]{0,47}$'){throw 'Compose项目名称无效。'}
if($settings['LOCAL_PORT'] -notmatch '^\d+$' -or [int]$settings['LOCAL_PORT'] -lt 1024 -or [int]$settings['LOCAL_PORT'] -gt 65535){throw 'LOCAL_PORT无效。'}
if($settings['PUBLIC_ORIGIN'] -and $settings['PUBLIC_ORIGIN'] -notmatch '^https://[A-Za-z0-9.-]+(:[0-9]+)?$'){throw 'PUBLIC_ORIGIN应为完整HTTPS域名，不含路径或尾部斜线。'}
foreach($key in @('ADMIN_PASSWORD','COMPOSE_PROJECT_NAME','APP_IMAGE','LOCAL_PORT','PUBLIC_ORIGIN','ALLOWED_EXTENSIONS')){Remove-Item -LiteralPath ('Env:\'+$key) -ErrorAction SilentlyContinue}
Invoke-Docker -DockerArguments @('compose','--env-file','.env','config','--quiet')
$image=$settings['APP_IMAGE']
if(-not $image){$image='tianbao-lite:2.0.0'}
function Test-LocalImage {
    $images=@(& docker image ls --quiet --filter ('reference='+$image))
    if($LASTEXITCODE -ne 0){throw '无法检查本机镜像。'}
    return $images.Count -gt 0
}
if(-not $BuildFromSource){
    if(Test-Path -LiteralPath 'image/tianbao-lite-2.0.0-linux-amd64.tar'){
        if($env:PROCESSOR_ARCHITECTURE -eq 'ARM64'){throw '此离线镜像为amd64，请使用源码包并加-BuildFromSource构建ARM64版本。'}
        Invoke-Docker -DockerArguments @('load','--input','image/tianbao-lite-2.0.0-linux-amd64.tar')
    }
}
if($BuildFromSource -or -not(Test-LocalImage)){Invoke-Docker -DockerArguments @('compose','--env-file','.env','build','app')}
Invoke-Docker -DockerArguments @('compose','--env-file','.env','up','-d','--no-build','--wait','--wait-timeout','120')
Write-Host ('Ready: http://127.0.0.1:'+$settings['LOCAL_PORT']+'/')
Write-Host '首次管理员账号：admin。请在本机.env的ADMIN_PASSWORD项查看初始密码；密码不会在终端显示。'
Write-Host '已有数据卷和账号会复用，修改.env不会重置旧账号密码。'
