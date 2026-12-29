#!/bin/bash
set -eu
for id in F X N; do
  (
    cd "$1"
    sha256sum "$id/pkg/stdlib/collections/count.go" "$id/pkg/x2fbench/ordinary_test.go"
    go tool objdump -s 'pkg/stdlib/collections.Count$' "x2f-$id.test" |
      awk 'NR==1 {print;next} {print $1,$4,($4=="CALL"?$5:"-")}' >"count-$id.ops"
    sha256sum "count-$id.ops"
    grep CALL "count-$id.ops"
  )
done
