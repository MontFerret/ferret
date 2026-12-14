#!/bin/bash
# Profile the unchanged timing binaries separately from the paired campaign.
set -eu
w=$1
mkdir -p evidence/profile
for id in F X; do
  bin=$w/x2f-$id.test
  for name in constant fixed128; do
    base=$w/profile-$id-$name
    out=evidence/profile/$id-$name.txt
    {
      sha256sum "$bin"
      OWNX2D_SCOPE=s3 taskset -c 1,2 "$bin" -test.cpu=2 -test.run='^$' -test.bench="^BenchmarkVM$/^${name}$" -test.benchtime=2s -test.cpuprofile="$base.cpu" -test.memprofile="$base.mem"
      go tool pprof -top -nodecount=30 "$bin" "$base.cpu"
      go tool pprof -sample_index=alloc_objects -top -nodecount=15 "$bin" "$base.mem"
    } >"$out" 2>&1
  done
done
