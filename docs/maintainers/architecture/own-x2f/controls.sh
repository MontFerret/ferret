#!/bin/bash
set -eu
out=$PWD/evidence
cd "$1/F"
for mode in s3 off; do
 pattern='^TestX2eSettlementRight$'
 if [[ $mode = s3 ]]; then pattern='^(TestReview|TestX2eSettlementRight)'; fi
 log="$out/F-$mode.txt"
 code=0
 OWNX2D_SCOPE=$mode go test -race -count=1 -timeout=120s -v -tags=ownx2d_managed,ownx2d_stripped -run "$pattern" ./pkg/review >"$log" 2>&1 || code=$?
 echo "$mode exit $code" >>"$log"
done
