.PHONY: build install compile compile-32bit test test-32bit doc fmt lint vet release bench
.PHONY: verify-fast verify verify-full verify-go
export CGO_ENABLED=0

DIR_BIN = ./bin
DIR_PKG = ./pkg
DIR_UAPI = ./uapi
DIR_TOOLS = ./tools
DIR_TOOL_APIREF = ${DIR_TOOLS}/apiref
DIR_TOOL_APIPUBLISH = ${DIR_TOOLS}/apipublish
DIR_TOOL_BENCHMONITOR = ${DIR_TOOLS}/benchmonitor
DIR_COMPAT = ./compat
DIR_SCRIPTS = ./scripts
DIR_TEST = ./test
DIR_INTEG = ${DIR_TEST}/integration
DIR_BENCH = ${DIR_TEST}/benchmarks
DIR_SEC = ${DIR_TEST}/security
BENCH_RUN ?= '^$$'
BENCH_FILTER ?= .
BENCH_TIME ?= 1s
BENCH_COUNT ?= 1
BENCH_TIMEOUT ?= 30m
STATICCHECK_VERSION = v0.7.0
GO_TOOLS_VERSION = v0.50.0
GO_PERF_VERSION = v0.0.0-20260813145340-fd4a688df892
REVIVE_VERSION = v1.15.0
STATICCHECK_FLAGS = -tests=false -checks=all,-U1000,-ST1000,-ST1001,-ST1020,-ST1022,-S1002

VERIFY_MODULE ?= .
VERIFY_PACKAGE ?= ./pkg/parser
VERIFY_TEST ?= TestQueryPayloadDirectAtomicFormsParse
unexport VERIFY_MODULE VERIFY_PACKAGE VERIFY_TEST

default: build

build: lint generate test compile

# See docs/maintainers/engineering/verification.md for scope and prerequisites.
# Copy literal values to separate environment variables so command-line Make
# variables cannot expand dollar signs in test names or paths.
verify-fast: export FERRET_VERIFY_MODULE_ARG := $(value VERIFY_MODULE)
verify-fast: export FERRET_VERIFY_PACKAGE_ARG := $(value VERIFY_PACKAGE)
verify-fast: export FERRET_VERIFY_TEST_ARG := $(value VERIFY_TEST)
verify-fast: verify-go
	go run ./scripts/verify-test "$$FERRET_VERIFY_MODULE_ARG" "$$FERRET_VERIFY_PACKAGE_ARG" "$$FERRET_VERIFY_TEST_ARG"

verify: verify-go
	go test ./...

verify-full: verify-go
	@for tool in staticcheck revive; do \
		command -v "$$tool" >/dev/null || { printf 'Verification blocked: %s is required on PATH.\n' "$$tool" >&2; exit 1; }; \
	done
	$(MAKE) test
	go test ./test/spec/...
	$(MAKE) lint
	$(MAKE) compile

verify-go:
	@command -v go >/dev/null || { printf 'Verification blocked: go is required on PATH.\n' >&2; exit 1; }

install-tools:
	go install honnef.co/go/tools/cmd/staticcheck@${STATICCHECK_VERSION} && \
	go install golang.org/x/tools/go/analysis/passes/fieldalignment/cmd/fieldalignment@${GO_TOOLS_VERSION} && \
	go install golang.org/x/tools/cmd/goimports@${GO_TOOLS_VERSION} && \
	go install golang.org/x/perf/cmd/benchstat@${GO_PERF_VERSION} && \
	go install github.com/mgechev/revive@${REVIVE_VERSION}

install:
	go get

compile:
	go build -v -o ${DIR_BIN}/ferret \
	${DIR_TEST}/cli.go

compile-32bit:
	GOOS=linux GOARCH=386 CGO_ENABLED=0 go build ./... && \
	GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -run '^$$' -exec=true ./...

test: test-unit test-integration test-security

test-32bit:
	GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -count=1 ./... && \
	GOOS=linux GOARCH=386 CGO_ENABLED=0 go -C ${DIR_TOOL_APIREF} env GOMOD GOVERSION && \
	GOOS=linux GOARCH=386 CGO_ENABLED=0 go -C ${DIR_TOOL_APIREF} test -count=1 ./... && \
	GOOS=linux GOARCH=386 CGO_ENABLED=0 go -C ${DIR_TOOL_APIPUBLISH} test -count=1 ./... && \
	GOOS=linux GOARCH=386 CGO_ENABLED=0 go -C ${DIR_TOOL_BENCHMONITOR} test -count=1 ./...

# Serialize go/packages type checking in apiref tests until https://go.dev/issue/81122 is fixed.
test-unit:
	CGO_ENABLED=1 go test -race ${DIR_PKG}/... ${DIR_UAPI}/... ${DIR_SCRIPTS}/... && \
	CGO_ENABLED=1 go -C ${DIR_TOOL_APIREF} env GOMOD GOVERSION && \
	CGO_ENABLED=1 GOMAXPROCS=1 go -C ${DIR_TOOL_APIREF} test -race ./... && \
	CGO_ENABLED=1 go -C ${DIR_TOOL_APIPUBLISH} test -race ./... && \
	CGO_ENABLED=1 go -C ${DIR_TOOL_BENCHMONITOR} test -race ./... && \
	CGO_ENABLED=1 go test -race ${DIR_COMPAT}/... .

test-integration:
	CGO_ENABLED=1 go test -race ${DIR_INTEG}/...

test-security:
	go test ${DIR_SEC}/...

clean:
	rm -rf ${DIR_BIN}/* && \
	rm -rf coverage.txt && \
	go clean -testcache

cover:
	go test -coverprofile=coverage.txt -covermode=atomic ${DIR_PKG}/... ${DIR_UAPI}/... && \
	curl -s https://codecov.io/bash | bash

bench-unit bench-config-unit: BENCH_PACKAGES ?= ${DIR_PKG}/... ${DIR_UAPI}/...
bench-integration bench-config-integration: BENCH_PACKAGES ?= ${DIR_BENCH}/...
bench-config-unit: BENCH_TIME = 500ms
bench-config-integration: BENCH_TIME = 1s
bench-config-unit bench-config-integration: BENCH_TIMEOUT = 55m
bench-config-unit bench-config-integration:
	@printf '%s\n' '${BENCH_TIME}' '${BENCH_TIMEOUT}' '${BENCH_PACKAGES}'

bench-unit bench-integration:
	go test ${BENCH_PACKAGES} -run ${BENCH_RUN} -bench '${BENCH_FILTER}' -benchmem -benchtime=${BENCH_TIME} -count=${BENCH_COUNT} -timeout ${BENCH_TIMEOUT}

bench: bench-unit bench-integration

generate:
	go generate ${DIR_PKG}/... && \
	make fmt

doc:
	godoc -http=:6060 -index

# http://golang.org/cmd/go/#hdr-Run_gofmt_on_package_sources
fmt:
	fieldalignment --fix  ./... && \
	(cd ${DIR_TOOL_APIREF} && fieldalignment --fix ./...) && \
	(cd ${DIR_TOOL_APIPUBLISH} && fieldalignment --fix ./...) && \
	(cd ${DIR_TOOL_BENCHMONITOR} && fieldalignment --fix ./...) && \
	go fmt ./... && \
	go -C ${DIR_TOOL_APIREF} fmt ./... && \
	go -C ${DIR_TOOL_APIPUBLISH} fmt ./... && \
	go -C ${DIR_TOOL_BENCHMONITOR} fmt ./... && \
	goimports -w -local github.com/MontFerret ./*.go ${DIR_PKG} ${DIR_UAPI} ${DIR_TOOLS} ${DIR_INTEG} ${DIR_E2E}

# https://github.com/mgechev/revive
# go get github.com/mgechev/revive
lint:
	staticcheck ${STATICCHECK_FLAGS} $$(go list . ${DIR_PKG}/... ${DIR_UAPI}/... | grep -v /fql) && \
	(cd ${DIR_TOOL_APIREF} && staticcheck ${STATICCHECK_FLAGS} $$(go list ./...)) && \
	(cd ${DIR_TOOL_APIPUBLISH} && staticcheck ${STATICCHECK_FLAGS} $$(go list ./...)) && \
	(cd ${DIR_TOOL_BENCHMONITOR} && staticcheck ${STATICCHECK_FLAGS} $$(go list ./...)) && \
	revive -config revive.toml -formatter stylish -exclude ./pkg/parser/fql/... -exclude ./vendor/... -exclude ./*_test.go ./...
