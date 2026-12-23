#!/bin/sh
# Compila Lanzadera (app, versión portable e instalador) para Windows x64
# desde cualquier sistema con Go 1.22+ y Python 3.
set -e
cd "$(dirname "$0")"
python3 build_web.py || python build_web.py
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GOFLAGS=-mod=mod GOPROXY=off GOSUMDB=off
mkdir -p cmd/installer/payload ../dist
LDF="-H windowsgui -s -w"
go build -trimpath -ldflags "$LDF" -o cmd/installer/payload/Lanzadera.exe ./cmd/app
go build -trimpath -ldflags "$LDF -X main.portableBuild=1" -o "../dist/Lanzadera (portable, para pruebas).exe" ./cmd/app
go build -trimpath -ldflags "$LDF" -o "../dist/Instalar Lanzadera.exe" ./cmd/installer
ls -la ../dist
