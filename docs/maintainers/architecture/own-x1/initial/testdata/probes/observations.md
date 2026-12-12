# Historical FQL probes

These cases characterize `5f387ebc` with the default compiler and VM settings. The
Go fixtures count calls on distinct pointers. A close increments a counter and
can return an error. There is no operating system resource behind it. Counts
stop after the indicated operations and before test cleanup closes the engine.

## Replay

From the directory containing these tests in a Ferret checkout with that
revision and its Go dependencies cached, run the following in a subshell.

```sh
(
  set -eu
  scratch=$(mktemp -d)
  git -C "$(git rev-parse --show-toplevel)" archive 5f387ebc | tar -x -C "$scratch"
  cp x1_*_test.go "$scratch/"
  cd "$scratch"
  export GOCACHE="$scratch/.cache" GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off
  go version
  gofmt -l x1_*_test.go
  go test -mod=readonly . -count=1 -run '^TestX1' -v -timeout 30s
  go test -mod=readonly . -count=20 -run '^TestX1' -timeout 30s
  go test -mod=readonly -race . -count=5 -run '^TestX1' -timeout 60s
)
```

Local runs used a disposable copy of the archive and a separate temporary
build cache. Go 1.27.4 on darwin/arm64 reported no formatting differences.
The verbose run and both repeated runs passed, with no race report. All 21
cases run sequentially. This does not test concurrent use of a session.

## Calls and results

- `TestX1Scalar` runs `RETURN ACQUIRE()` via the raw VM and then via
  `Engine.Run`, with the callback returning the same pointer each time.
  Session and plan close hooks ran in that order before the first public read.
  The handle saw zero closes at scalar EOF. Two calls to `Result.Close`
  both returned the injected error and reached the handle twice in total.
- `TestX1Session` runs `RETURN @handle` twice on one session, then closes the
  session and plan. Both results yielded the same parameter pointer.
  Close counts after session and plan, first result, then second result
  were 0, 1 and 2.
- `TestX1Graph` passes the handle through an identity FQL function, then sends
  `{left: [x], right: x}` to a native callback that retains and returns it.
  Both paths pointed to the handle. Replacing `right` through the retained
  map before `Next` changed the returned object. Closing the scalar result
  reached neither the original nor replacement handle.
- An initial alias check failed for `FUNC wrap(x) => {left: [x], right: x}
  RETURN RETAIN(wrap(ACQUIRE()))`. The separate `TestX1GraphInsideFunction`
  reproduced Go `nil` for `left[0]` and `runtime.None` for `right`, with zero
  handle closes. The cause was not isolated.
- `TestX1CallExits` counted zero handle closes in five cases. A sink and a
  protected call returning its argument plus an error yielded `NONE` and
  their results were closed. The unprotected value-plus-error call, a panic
  inside a protected call and an after-run hook rejecting a successful VM
  return each yielded no public result. Each error matched its sentinel
  through `errors.Is`.

## Iteration

Each source yields 1, 2 and 3 unless interrupted. `TestX1Loop` runs
`FOR x IN @src RETURN x` with an optional `LIMIT 1`. `TestX1Rows` runs
`RETURN @src`. Every public result obtained was explicitly closed.

| Case | Outcome | Iterate calls | Cursor Next calls | Cursor closes | Source closes |
| --- | --- | ---: | ---: | ---: | ---: |
| Loop through EOF | 3 rows | 1 | 4 | 1 | 0 |
| Loop with limit | 1 row | 1 | 2 | 1 | 0 |
| Loop with second Next failure | Run error | 1 | 2 | 0 | 0 |
| Loop with cursor close failure | Run error | 1 | 4 | 1 | 0 |
| Rows unread | No reads | 0 | 0 | 0 | 1 |
| Rows partially read | 1 row | 1 | 1 | 0 | 1 |
| Rows through EOF | 3 rows | 1 | 4 | 0 | 1 |
| Rows with second Next failure | 1 row then error | 1 | 2 | 0 | 1 |

The direct rows result opened the cursor on the first read. Repeating a
terminal read returned the same EOF or error without another cursor call.

## Event streams

`TestX1WaitFor` executes `LET obs = @obs WAITFOR EVENT "test" IN obs TIMEOUT 1000 RETURN 1`
with a buffered event, closed empty channel or buffered error. The fourth case
uses `TIMEOUT 20`, cancels synchronously inside `Read`, checks that the read
context reports cancellation and returns an open silent channel. No producer
goroutine or polling sleep is involved. Each case subscribed once and called
`Read` once. The observable received zero closes.

| Channel | Run outcome | Stream closes |
| --- | --- | ---: |
| Event | 1 | 1 |
| EOF | 1 | 0 |
| Error message | Error matching the message cause | 0 |
| Silent after cancellation | Error matching `runtime.ErrTimeout` | 0 |
