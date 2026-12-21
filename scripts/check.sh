#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
case "${1:-}" in
    '') lint=true ;;
    --tests-only) lint=false ;;
    *) echo 'Usage: check.sh [--tests-only]' >&2; exit 1 ;;
esac
mkdir -p build
python3 scripts/test-app-metadata.py
python3 scripts/test-packaging.py
python3 scripts/test-release.py
./scripts/go.sh mod verify
# modernc.org/sqlite is validated against the libc its own go.mod names, and no other.
libc_wanted=$(awk '$1 == "modernc.org/libc" { print $2 }' "$(./scripts/go.sh list -m -f '{{.GoMod}}' modernc.org/sqlite)")
libc_locked=$(./scripts/go.sh list -m -f '{{.Version}}' modernc.org/libc)
if [ "$libc_locked" != "$libc_wanted" ]; then
    echo "modernc.org/libc is $libc_locked, and modernc.org/sqlite needs $libc_wanted: run go get modernc.org/libc@$libc_wanted" >&2
    exit 1
fi
if [ "$lint" = true ]; then
    golangci-lint run ./assets/... ./cmd/... ./internal/...
fi
# Count library code exercised by CLI tests; exclude local programs under build/.
./scripts/go.sh test -race -coverpkg=./assets/...,./cmd/...,./internal/... -coverprofile=build/coverage.txt ./assets/... ./cmd/... ./internal/...
if [ "$lint" = true ]; then
    go-test-coverage --config=.testcoverage.yml
fi
./scripts/go.sh vet -tags agentonly ./assets/... ./cmd/... ./internal/...
./scripts/go.sh test -tags agentonly ./assets/... ./cmd/... ./internal/...
