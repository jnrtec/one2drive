$ErrorActionPreference = 'Stop'

$sourceExe = Join-Path $PSScriptRoot 'One2Drive.exe'
$sourceIco = Join-Path $PSScriptRoot 'One2Drive.ico'
if (-not (Test-Path $sourceExe)) {
    $sourceExe = Join-Path $PSScriptRoot 'dist\One2Drive.exe'
    $sourceIco = Join-Path $PSScriptRoot 'dist\One2Drive.ico'
}
if (-not (Test-Path $sourceExe)) {
    throw "Executavel One2Drive.exe nao encontrado nesta pasta nem em dist\. Extraia o ZIP completo ou execute .\build.ps1."
}

$installDir = Join-Path $env:LOCALAPPDATA 'One2Drive'
New-Item -ItemType Directory -Force -Path $installDir | Out-Null

$targetExe = Join-Path $installDir 'One2Drive.exe'
$targetIco = Join-Path $installDir 'One2Drive.ico'
Copy-Item -Force -Path $sourceExe -Destination $targetExe
if (Test-Path $sourceIco) {
    Copy-Item -Force -Path $sourceIco -Destination $targetIco
}

$shell = New-Object -ComObject WScript.Shell
$desktopDir = [Environment]::GetFolderPath('Desktop')
$startMenuDir = Join-Path ([Environment]::GetFolderPath('Programs')) 'One2Drive'
New-Item -ItemType Directory -Force -Path $startMenuDir | Out-Null

foreach ($lnkPath in @(
    (Join-Path $desktopDir 'One2Drive.lnk'),
    (Join-Path $startMenuDir 'One2Drive.lnk')
)) {
    $shortcut = $shell.CreateShortcut($lnkPath)
    $shortcut.TargetPath = $targetExe
    $shortcut.WorkingDirectory = $installDir
    $shortcut.Description = 'One2Drive - Migracao inteligente entre OneDrive e Google Drive'
    if (Test-Path $targetIco) {
        $shortcut.IconLocation = "$targetIco,0"
    } else {
        $shortcut.IconLocation = "$targetExe,0"
    }
    $shortcut.Save()
    Write-Output "Atalho criado: $lnkPath"
}

Write-Output "One2Drive instalado em: $installDir"
