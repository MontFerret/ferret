#!/bin/bash
set -eu
out=$PWD/evidence
cd "$1/$2"
code=0
go test -json -count=1 -timeout=120s ./pkg/runtime ./pkg/sdk ./pkg/vm ./pkg/stdlib/collections ./pkg/engine ./pkg/engine/internal/session ./pkg/encoding/json ./test/integration/vm >"$out/$2.jsonl" 2>&1 || code=$?
echo "$2 exit $code" >"$out/$2.status"
