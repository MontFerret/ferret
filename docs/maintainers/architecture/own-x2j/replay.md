# Replaying the bounded evidence

Use a fresh external scratch directory and a full Ferret clone with the [pinned Git objects](evidence/baseline/generate.log), X2g, X2h and X2i. Work from the X2j module at the PR head. Use a clean, private Go cache, prepopulated module cache, Bash, Go 1.27.4 and a C compiler. Allow enough disk for independent exports. Run each command with a wall timeout and a shorter test deadline. The supplied kit guard and any original ledgers stay external. Replaying saved data does not reopen a run.

```bash
d=$PWD
repo=$(git rev-parse --show-toplevel)
s=$(mktemp -d)
s=$(cd "$s" && pwd -P)
w=$s/w
g=062bbe7f43944ce9718470e0f6fcac6caef68184
i=ae9e710fedf25bc2de03c24b7aed71760312bb61
h=b7e5061206fdb59411c6bc999dab73a7ece15075
p=6c656a22056df37da4103596ba31510b4801c0f6
base=docs/maintainers/architecture
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1 GOFLAGS= GOPROXY=off GOCACHE="$s/gocache"
bound() { /usr/bin/perl -e 'alarm shift; exec @ARGV or die $!' "$@"; }
git -C "$repo" archive "$i" "$base/own-x2i" | tar -xf - -C "$s"
prior="$s/$base/own-x2i"
(cd "$prior/evidence/qualification" && shasum -a 256 -c "$d/evidence/baseline/history.sha256")
bound 90 go test -count=1 -timeout=60s ./...
bound 90 go vet ./...
bound 60 go run ./cmd/join "$prior/evidence/qualification" "$s/rejoin" >"$s/join.log"
diff -u evidence/migration/join.log "$s/join.log"
diff -r evidence/migration/join "$s/rejoin"
```

The join reads the committed G, MG and optional J events. The baseline report was produced before J existed. Each stream must parse with matching starts and terminals. Package plus full path is the key. Diff the TSV files as decompressed content if the gzip implementation changes.

## Generate, then separate broad and focused tests

```bash
git clone --shared --no-checkout "$repo" "$s/ref"
git -C "$s/ref" checkout --detach "$g"
gdir="$s/ref/$base/own-x2g"
fdir="$w/x2f-src/$base/own-x2f"
mkdir -p "$s/P" "$s/q/evidence"
git -C "$repo" archive "$p" | tar -xf - -C "$s/P"
git -C "$repo" show "$h:$base/own-x2h/testdata/entry_test.go" >"$s/entry_test.go"
(cd "$gdir" && bound 600 go run . "$w" && bound 300 go run ./cmd/freeze "$w" >"$s/freeze.txt")
diff -u evidence/baseline/sources.txt "$s/freeze.txt"
(cd "$w/G" && bound 240 go test -json -count=1 -timeout=120s ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification) >"$s/focus.jsonl"
(cd "$gdir" && bound 60 go run ./cmd/regress "$prior/evidence/qualification/G/focus.jsonl.gz" "$s/focus.jsonl")
printf '{"Replace":{"%s/pkg/internal/lifetime/x2h_test.go":"%s"}}\n' "$w/G" "$s/entry_test.go" >"$s/entry.json"
(cd "$w/G" && bound 180 go test -overlay="$s/entry.json" -count=1 -timeout=120s -v -run '^TestWrappedEntry$' ./pkg/internal/lifetime)
cp -a "$w/MG" "$w/J"
for name in scan session; do
  gzip -dc "testdata/migration/$name.patch.gz" | (cd "$w/J" && git apply -p1 -)
done
for id in G MG J; do
  (cd "$s/q" && bound 300 bash "$fdir/suite.sh" "$w" "$id")
  cat "$s/q/evidence/$id.status"
done
```

The pinned script selects runtime, sdk, vm, stdlib/collections, engine, engine/internal/session, encoding/json and test/integration/vm with `go test -json -count=1 -timeout=120s`. Read each recorded exit. All three are 1 here. No migrated filter. Sanitize scratch and home paths and gzip raw streams with `gzip -n -9`. The historical MG selection and B0 come from X2i. X2g's cmd/regress compares the focused events.

## Overlay probes

Each line below is one invocation. Use the named tree as working directory, numeric limits as above, and no retries for product failures. This shell function describes delivery of unchanged fixture sources into the Go build. It does not copy them into the export. Paths must be simple absolute paths without JSON metacharacters. Use the retained initial build log for the superseded legacy import collision.

```bash
probe_files() {
  local root=$1 pkg=$2 pattern=$3 files=$4 sep= file
  shift 4
  {
    printf '{"Replace":{'
    for file in $files; do
      printf '%s"%s/%s/x2j_%s":"%s/testdata/%s"' "$sep" "$root" "$pkg" "${file##*/}" "$d" "$file"
      sep=,
    done
    printf '}}\n'
  } >"$s/overlay.json"
  (cd "$root" && bound 230 go test -overlay="$s/overlay.json" -timeout=90s -count=1 -v -run "$pattern" "$@" "./$pkg")
}
probe_files "$w/G" pkg/xqualification '^TestJ(FrameFailure|ReturnBorrow|PoolStale)$' 'migration/legacy_test.go migration/replacement_test.go'
probe_files "$s/P" pkg/engine '^Test(JCodecAdmission|SessionCustomCodecRetainsOwnershipHook|SessionBuiltinAdoptsStoredChildrenBeforeRootHook|MaterializeCanceledRootRetainsDiscoveredResources|JSONCodecRejectsNonFiniteFloats)$' routes/codec_p_test.go ./pkg/engine/internal/session ./pkg/encoding/json
probe_files "$w/G" pkg/engine '^TestJCodec$' routes/codec_g_test.go
probe_files "$s/P" pkg/engine '^TestJDebugAdmission$' routes/debug_p_test.go
probe_files "$w/G" pkg/engine '^TestJDebugAdmission$' routes/debug_g_test.go
streams='routes/stream_fixture_test.go routes/stream_test.go'
probe_files "$s/P" test/integration/vm '^Test(JWaitDispatch|ManagedStreamGroupOpensEachArmOnce)$' "$streams routes/stream_grant_p_test.go" -race ./pkg/vm
probe_files "$w/G" test/integration/vm '^TestJWaitDispatch$' "$streams" -race
```

```bash
probe_files "$s/P" pkg/vm '^Test(JVM|Lifecycle_ExplicitCloseOneAliasLeavesOtherStale|Lifecycle_ExplicitCloseRemovesOwnership|OpClose_DoesNotDoubleCloseTrackedValueAtRunEnd|OpClose_DuplicateAliasClosesExactlyOnce|IteratorCreationOwnsCancellation)$' routes/vm_test.go
probe_files "$w/G" pkg/vm '^TestJVM$' routes/vm_test.go
```

```bash
probe_files "$s/P" pkg/runtime '^TestJRow$' 'routes/rows_test.go routes/rows_p_test.go'
probe_files "$w/G" pkg/runtime '^TestJRow$' 'routes/rows_test.go routes/rows_g_test.go'
```

```bash
probe_files "$w/G" pkg/xqualification '^TestJ(Default|TwoResults|Dependents|Pending)$' 'limits/capacity_test.go limits/pending_test.go' -race
```

## Compiled surfaces and tiny partner modules

```bash
(cd "$fdir" && bound 170 go run ./cmd/api "$w/view-G")
bound 200 go run ./cmd/surface "$s/api-surface" "$w/alpha" "$s/P" "$w/G"
for file in "$s"/api-surface/*.tsv; do
  gzip -dc "$d/evidence/api/surface/${file##*/}.gz" | cmp - "$file" || exit 1
done
e="$s/results"
mkdir -p "$e/api"
author() {
  local id=$1 root=$2 out="$s/partner-$1" name status
  mkdir -p "$out"
  sed '1s|github.com/MontFerret/ferret/v2|example.org/partner|' "$root/go.mod" >"$out/go.mod"
  printf '\nrequire github.com/MontFerret/ferret/v2 v2.0.0-alpha.64\nreplace github.com/MontFerret/ferret/v2 => %s\n' "$root" >>"$out/go.mod"
  cp "$root/go.sum" "$out/go.sum"
  cp "$d"/testdata/api/*.go "$out"
  cp "$fdir/testdata/partner/ordinary_test.go" "$out"
  shift 2
  for name in "$@"; do
    status=0
    (cd "$out" && bound 140 go test -timeout=70s -count=1 -v -gcflags=-e common_test.go "${name}_test.go") >"$s/$id-$name.log" 2>&1 || status=$?
    sed -e "s|$s|\$scratch|g" -e "s|$HOME|\$HOME|g" "$s/$id-$name.log" >"$e/api/$id-$name.log"
    echo "$id/$name exit $status" | tee -a "$e/api/status.log"
    tail -6 "$e/api/$id-$name.log"
  done
}
author alpha "$w/alpha" released unchanged
author P "$s/P" released unchanged p_author ordinary
author G "$w/G" released unchanged p_author g_author
```

For that last block set `e="$s/results"` first so logs stay external. The pinned checker runs ordinary, catalog and optional examples. Compare the inventory digests and [individual exit statuses](evidence/api/status.log). Expected compile failures are recorded independently of behavioral assertions. Resolve the [contrib paths](evidence/api/contrib.tsv) at `79282fc316a9e909932a9c005c8eac0d6e43a466` using a read-only file API and compare Git blob IDs.

## Verify the frozen cost data

```bash
bound 60 go build -trimpath -o "$s/pairs" ./cmd/pairs
"$s/pairs" check evidence/cost
"$s/pairs" report evidence/cost "$s/reduced"
for name in absolute paired summary; do cmp "evidence/cost/$name.tsv" "$s/reduced/$name.tsv"; done
```

The following records the original build and campaign procedure for a separate authorized reproduction. It requires a fresh scratch directory. Do not sample while verifying the archived evidence. Preserve flags and process order, adapt the host record to the actual machine, and use a new freeze. The driver refuses a changed freeze and an existing raw stream. Run from the research module, using the exported variables above. Bound the build batch to 540 seconds, the preflight batch to 175 and the campaign to 255. Build output lists P, G and NG hashes in that order.

```bash
cost="$s/new-cost"
mkdir -p "$cost"
cp evidence/cost/protocol.md "$cost/"
{ date -u; sw_vers; sysctl machdep.cpu.brand_string hw.memsize hw.logicalcpu hw.physicalcpu vm.loadavg
  pmset -g batt | head -1; go version; go env GOOS GOARCH GOARM64 CGO_ENABLED GOTOOLCHAIN GOFLAGS GOWORK GOPROXY
  printf 'GOMAXPROCS=%s\nGOGC=%s\nGOMEMLIMIT=%s\nGODEBUG=%s\n' "$GOMAXPROCS" "$GOGC" "${GOMEMLIMIT-unset}" "${GODEBUG-unset}"
} >"$cost/host.txt"
set -e
build_cost() {
  local id=$1 root=$2 out="$s/bin-$1" cover="github.com/MontFerret/ferret/v2/pkg/vm,github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
  mkdir -p "$out"
  if [ "$id" != P ]; then cover="$cover,github.com/MontFerret/ferret/v2/pkg/internal/lifetime"; fi
  sed '1s|github.com/MontFerret/ferret/v2|example.org/measure|' "$root/go.mod" >"$out/go.mod"
  printf '\nrequire github.com/MontFerret/ferret/v2 v2.0.0-alpha.64\nreplace github.com/MontFerret/ferret/v2 => %s\n' "$root" >>"$out/go.mod"
  cp "$root/go.sum" "$out/go.sum"
  cp "$d"/testdata/cost/*.go "$out"
  (cd "$out" && bound 210 go test -c -trimpath -buildvcs=false -mod=readonly -tags=x2jaudit -covermode=count -coverpkg="$cover" -o audit.test . && bound 210 go test -c -trimpath -buildvcs=false -mod=readonly -o timed.test . && shasum -a 256 *.test)
}
{
build_cost P "$s/P"
build_cost G "$w/G"
build_cost NG "$w/NG"
} >"$cost/build.log" 2>&1
{
mkdir -p "$s/profiles"
for id in P G NG; do
  for row in fixedRaw fixed native1000 scan1 scan100 scan1000; do
    echo "audit $id $row"
    (cd "$s/bin-$id" && bound 32 ./audit.test -test.timeout=22s -test.v -test.run="^TestJAudit$/^$row$" -test.coverprofile="$s/profiles/$id-$row.out")
  done
done
} >"$cost/audit.log" 2>&1
(cd "$s/profiles" && for name in *.out; do
  echo "$name"
  grep -E 'pkg/(vm/(vm|result)|stdlib/collections/count|internal/lifetime/boundary).go:' "$name"
done) | gzip -9n >"$cost/coverage.txt.gz"
bound 40 "$s/pairs" freeze "$s" "$cost" >"$cost/freeze.txt"
bound 255 "$s/pairs" sample "$s" "$cost"
bound 35 "$s/pairs" report "$cost" "$cost"
```
