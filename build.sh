#!/bin/sh
set -eu

mkdir -p dist
go test ./...
arch=$(go env GOARCH)
CGO_ENABLED=1 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags '-s -w' -o "dist/one2drive-linux-$arch" .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags '-s -w -H=windowsgui' -o dist/One2Drive.exe .
