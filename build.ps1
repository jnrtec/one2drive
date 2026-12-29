$ErrorActionPreference = 'Stop'

New-Item -ItemType Directory -Force -Path 'dist' | Out-Null
go test ./...
if ($LASTEXITCODE -ne 0) { throw 'go test failed' }

$oldGoos = $env:GOOS
$oldGoarch = $env:GOARCH
$oldCgo = $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    go build -trimpath -ldflags '-s -w -H=windowsgui' -o 'dist/One2Drive.exe' .
    if ($LASTEXITCODE -ne 0) { throw 'Windows build failed' }
    go run . -export-icon 'dist/One2Drive.ico'
    if ($LASTEXITCODE -ne 0) { throw 'Icon export failed' }
} finally {
    $env:GOOS = $oldGoos
    $env:GOARCH = $oldGoarch
    $env:CGO_ENABLED = $oldCgo
}
