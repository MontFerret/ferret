#!/bin/bash
set -eu
out=$PWD/evidence
cd "$1/X"
go test -v -count=1 -timeout=120s ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification >"$out/qualification.txt" 2>&1
go test -race -count=3 -timeout=180s -v -skip 'LiveChurn|Retention' ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification >"$out/race.txt" 2>&1
go test -v -count=1 -run '^(TestJSONCodecRejectsNonFiniteFloats|TestResultMaterialize.*)$' ./pkg/encoding/json ./pkg/vm >"$out/compat.txt" 2>&1
