#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
command -v bun >/dev/null || { echo "bun not found on PATH"; exit 1; }
command -v go >/dev/null || { echo "go not found on PATH"; exit 1; }
echo "== frontend =="
(cd web && bun install && bun run build)
echo "== backend =="
go build -o sdui .
echo "Done: ./sdui  (start your sd-server first, then run ./sdui -> http://127.0.0.1:8080)"
