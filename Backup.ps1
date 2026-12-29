$ErrorActionPreference='Stop'
Set-Location -LiteralPath $PSScriptRoot
if(-not(Test-Path -LiteralPath '.env')){throw '尚未生成本机配置。'}
$container=(& docker compose --env-file .env ps -q app).Trim()
if($LASTEXITCODE -ne 0 -or -not $container){throw '请先启动本项目应用后再备份。'}
$target=Join-Path $PSScriptRoot ('backups/'+(Get-Date -Format 'yyyyMMdd-HHmmss'))
New-Item -ItemType Directory -Path (Join-Path $target 'data') -Force|Out-Null
docker compose --env-file .env stop app
if($LASTEXITCODE -ne 0){throw '停止失败，未开始复制数据。'}
try{
    docker cp "${container}:/data/." (Join-Path $target 'data')
    if($LASTEXITCODE -ne 0){throw '数据复制失败。'}
    Copy-Item -LiteralPath '.env','compose.yaml','VERSION' -Destination $target
    $logProcess=Start-Process -FilePath (Get-Command docker).Source -ArgumentList @('logs','--tail','1000',$container) -RedirectStandardOutput (Join-Path $target 'app.stdout.log') -RedirectStandardError (Join-Path $target 'app.stderr.log') -WindowStyle Hidden -Wait -PassThru
    if($logProcess.ExitCode -ne 0){throw '日志备份失败。'}
    $hashes=Get-ChildItem -LiteralPath $target -File -Recurse|ForEach-Object{[PSCustomObject]@{path=$_.FullName.Substring($target.Length+1);sha256=(Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash}}
    $hashes|ConvertTo-Json|Set-Content -LiteralPath (Join-Path $target 'hashes.json') -Encoding utf8
}finally{
    docker compose --env-file .env start app
    if($LASTEXITCODE -ne 0){Write-Warning '应用恢复启动失败，请检查容器状态。'}
}
Write-Host ('备份位置：'+$target)
Write-Host '备份包含账号、记录、附件及密钥，只能私密保管，禁止上传公开仓库。'
