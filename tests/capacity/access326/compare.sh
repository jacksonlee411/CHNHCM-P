#!/bin/sh
# Independent measurement only. The product build has no CEL dependencies.
set -eu
root=$(git rev-parse --show-toplevel)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp "$root/tests/capacity/access326/conditions.go.txt" "$work/conditions_test.go"
cd "$work"
export GOWORK=off
go mod init chnhcm.local/chnhcm/evaluation
go mod edit -require=chnhcm.local/chnhcm@v0.0.0 -replace="chnhcm.local/chnhcm=$root" -require=cel.dev/cel-go@v0.33.5
go mod tidy
go test -v -bench=. -benchmem -benchtime=20000x -count=3 .
