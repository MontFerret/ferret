#!/usr/bin/env bash
# Pass a clean P archive and the generated, frozen G export. Work only in scratch.
set -euo pipefail
if [ "$#" -ne 2 ]; then
    echo 'Usage: bash replay.sh P_DIRECTORY G_DIRECTORY' >&2
    exit 2
fi
here=$(cd "$(dirname "$0")" && pwd -P)
p=$(cd "$1" && pwd -P)
g=$(cd "$2" && pwd -P)
export LC_ALL=C GOWORK=off GOTOOLCHAIN=local GOFLAGS= GOPROXY=off CGO_ENABLED=1 GOMAXPROCS=4
root=$(mktemp -d)
trap 'rm -rf -- "$root"' EXIT
go version
unformatted=$(gofmt -l "$here")
test -z "$unformatted"

check_sources() {
    local src=$1 expected=$2 digest
    digest=$(cd "$src" && find . -type f ! -path './pkg/x2fbench/*' | sort |
        tr '\n' '\0' | xargs -0 shasum -a 256 | shasum -a 256 | awk '{print $1}')
    echo "Source SHA256 $digest"
    test "$digest" = "$expected"
}

check_positive() {
    local log=$1
    grep -q '^--- PASS: TestObserved ' "$log"
    grep -q '^--- PASS: TestMissingSiblingControl ' "$log"
    test "$(grep -c '^=== RUN' "$log")" -eq 2
}

run_partner() (
    local name=$1 src=$2 adapter=$3 mismatch=$4
    echo "== $name =="
    mkdir "$root/$name"
    cd "$root/$name"
    sed '1s|github.com/MontFerret/ferret/v2|example.org/partner|' "$src/go.mod" >go.mod
    printf '\nrequire github.com/MontFerret/ferret/v2 v2.0.0-alpha.64\nreplace github.com/MontFerret/ferret/v2 => "%s"\n' "$src" >>go.mod
    cp "$src/go.sum" "$here"/*_test.go "$here/$adapter/adapter_test.go" .
    if (cd "$src" && go doc ./pkg/runtime CleanupPanic) >surface.txt 2>&1; then
        test "$name" = P
        grep -q 'type CleanupPanic' surface.txt
    else
        test "$name" = G
        grep -q 'no symbol CleanupPanic in package' surface.txt
    fi
    cat surface.txt
    if grep -q '^go:' surface.txt; then
        echo 'Resolve module errors before interpreting the public API query.' >&2
        exit 1
    fi
    go vet -mod=readonly .
    echo 'vet passed'
    local tests='^(TestObserved|TestMissingSiblingControl)$'
    echo 'Observed and control'
    go test -mod=readonly -v -count=1 -timeout=60s -run "$tests" . | tee observed.log
    check_positive observed.log
    echo 'Observed and control (-race)'
    go test -mod=readonly -race -v -count=1 -timeout=90s -run "$tests" . | tee race.log
    check_positive race.log
    echo 'Proposal (separate expected failure)'
    local status=0
    go test -mod=readonly -v -count=1 -timeout=60s -run '^TestProposed$' . >proposal.log 2>&1 || status=$?
    cat proposal.log
    test "$status" -eq 1
    test "$(grep -c '^=== RUN' proposal.log)" -eq 1
    grep -q '^--- FAIL: TestProposed ' proposal.log
    grep -Fq "proposal mismatch [$mismatch]" proposal.log
    test "$(grep -c '^--- FAIL:' proposal.log)" -eq 1
    # Only the observation and the expected mismatch may accompany this failure.
    test "$(grep -cE '^    .+_test\.go:[0-9]+:' proposal.log)" -eq 2
    if grep -Eq 'panic: test timed out|^panic:|^fatal error:|build failed|no tests to run' proposal.log; then
        exit 1
    fi
    echo "Proposal failed as expected ($mismatch)"
)

check_sources "$p" f07af646cd957208309a9ef973038a109e1567652ca745092694849757f5e07b
check_sources "$g" cd97be6e086322bfec9760e673c3a0345b4e584251ba115c6e1359b5aba2d22a
run_partner P "$p" p 'release-order'
run_partner G "$g" g 'B-identity typed-panic'
echo 'Both baselines and negative controls reproduced. Neither snapshot meets the proposal.'
