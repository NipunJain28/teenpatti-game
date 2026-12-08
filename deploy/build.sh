#!/usr/bin/env bash
# Builds a Linux ARM64 server binary (for the Oracle Ampere VM) into deploy/out.
set -euo pipefail
cd "$(dirname "$0")/.."

mkdir -p deploy/out
(cd server && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o ../deploy/out/teenpatti .)
echo "built deploy/out/teenpatti"
