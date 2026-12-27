# Android live preview. Run from PowerShell with .\dev.ps1 [-Device SERIAL].
param([string]$Device, [switch]$Stop)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$cli = Join-Path $PSScriptRoot '.mygo\due-mygo.exe'
$watcher = Get-Process -Name due-mygo -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -eq $cli }
if ($Stop) {
    # Stop this checkout's watcher and its logcat client, leaving the app installed.
    foreach ($process in $watcher) {
        taskkill.exe /PID $process.Id /T /F
    }
    return
}
if ($watcher) {
    Write-Host 'Preview already running. Use .\dev.ps1 -Stop before restarting.'
    return
}
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $env:Path = "$env:LOCALAPPDATA\Programs\Go1.27.3\bin;$env:Path"
}
if (-not $env:ANDROID_HOME) { $env:ANDROID_HOME = $env:ANDROID_SDK_ROOT }
if (-not $env:ANDROID_HOME) { $env:ANDROID_HOME = "$env:LOCALAPPDATA\Android\Sdk" }
$env:ANDROID_NDK_HOME = "$env:ANDROID_HOME\ndk\27.1.12297006"
$env:Path = "$env:ANDROID_HOME\platform-tools;$env:Path"
$env:PYTHONUTF8 = '1'
$adb = Join-Path $env:ANDROID_HOME 'platform-tools\adb.exe'
$devices = @(& $adb devices | ForEach-Object {
    if ($_ -match '^(\S+)\s+device$') { $Matches[1] }
})
if (!$Device -and $devices.Count -eq 1) { $Device = $devices[0] }
if (!$Device -or $Device -notin $devices) {
    & $adb devices -l
    throw 'Connect one authorized phone, or run .\dev.ps1 -Device SERIAL'
}
go mod download
if ($LASTEXITCODE) { throw 'Go dependencies failed' }
$module = go list -m -f '{{.Dir}}' github.com/egoist/mygo
if ($LASTEXITCODE -or !$module) { throw 'MyGo module not found' }
python3 android/host.py $module .mygo --dev
if ($LASTEXITCODE) { throw 'MyGo dev host build failed' }
& .\.mygo\due-mygo.exe dev -platform android -device $Device
exit $LASTEXITCODE
