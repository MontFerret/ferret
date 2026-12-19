#!/bin/bash
set -eu
export LC_ALL=C
echo "policy $(git rev-parse HEAD:REVIEW.md)"
go version
for tree in alpha B0 B4 F X N M; do
  (cd "$1/$tree"; find . -type f ! -path './pkg/x2fbench/*' -print0 | sort -z | xargs -0 sha256sum | sha256sum | sed "s/  -/  $tree/")
done
find . -type f ! -path './evidence/*' \( -name '*.go' -o -name go.mod -o -name '*.sh' \) -print0 |sort -z | xargs -0 sha256sum
