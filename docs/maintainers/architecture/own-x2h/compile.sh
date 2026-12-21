#!/bin/bash
# Compile only. Use a new scratch directory for the cross-built test binaries.
set -eu
w=$1
out=$2
mkdir "$out"
for id in G H; do
  cd "$w/$id"
  for target in minimum linux386; do
    (
      if [ "$target" = minimum ]; then
        export GOTOOLCHAIN=go1.26.0
      else
        export GOOS=linux GOARCH=386 CGO_ENABLED=0
      fi
      echo "== $id $target"
      go version
      go env GOOS GOARCH CGO_ENABLED
      mkdir "$out/$id-$target"
      go build ./pkg/...
      echo "go build ./pkg/... passed"
      if [ "$target" = linux386 ]; then
        go vet ./pkg/internal/lifetime ./pkg/sdk ./pkg/runtime ./pkg/stdlib/collections ./pkg/review ./pkg/xqualification
        echo "go vet six packages passed"
      fi
      go test -c -o "$out/$id-$target/" ./pkg/internal/lifetime ./pkg/vm ./pkg/sdk ./pkg/runtime ./pkg/stdlib/collections ./pkg/review ./pkg/xqualification
      set -- "$out/$id-$target"/*.test
      test "$#" -eq 7
      echo "go test -c seven packages passed"
    )
  done
done
