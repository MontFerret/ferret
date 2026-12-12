# Raw VM observations

Copy `modern_test.go` and `fixtures_test.go` to `ownx1/` in each unpacked archive. Run from its
module root with a writable Go build cache and cached dependencies.

```sh
export GOWORK=off
gofmt -l ownx1/*.go
go test -mod=readonly ./ownx1 -count=1 -run '^TestModern' -v -timeout 30s
go test -mod=readonly ./ownx1 -count=20 -run '^TestModern' -timeout 30s
go test -mod=readonly -race ./ownx1 -count=5 -run '^TestModern' -timeout 60s
```

Both archives passed on Go 1.27.4 darwin/arm64. Each pass executed 23
cases at each of None, Basic and Full (numeric 0, 1 and 2). The four close
counts follow Run, first and repeated Result.Close, then VM.Close. With no
result the two middle readings repeat the post-Run count. These fixtures use
distinct counting pointers, no OS handles and no explicit adoption.

The only difference between the two verbose observation logs was the
`cleanupMatch` value in TestModernTwoFaults. Both VMs closed a cursor once
before returning a second-Next failure. When Close failed too, errors.Is on
the Run error matched the read error on both and the release error only on
feature. The cross-archive test logs this distinction and checks the shared
read failure and physical close counts.

- Caught body failure gave one read, one failing callback and an empty list.
  Without LIMIT, catch targeted CLOSE at PC 9 and the cursor closed during
  Run. With LIMIT 1, catch targeted PC 12 beyond CLOSE at 11. The cursor
  closed only at the first result close. Ordinary EOF, successful LIMIT 1
  and second-Next error closed by Run after 4, 2 and 2 reads respectively.
- Timed WAITFOR closed the stream by Run on event, EOF and message error.
  Every case observed one subscription and read. Neither the observable nor
  the iterable parameter was closed. No timeout or cancellation was injected.
- Both graph paths preserved the original pointer. The first result close
  counts below held across levels and archives. Run saw zero and later
  closes added zero. Protected and unprotected callbacks returning a fresh
  handle together with an error both left it at zero.

| Returned expression | Fresh host result | Parameter |
| --- | ---: | ---: |
| Direct or FQL identity | 1 | 0 |
| Native identity | 1 | 1 |
| Graph built by caller, with or without FQL identity, then native identity | 0 | 0 |
| Graph built by FQL wrapper, then native identity | 1 | 0 |

An initial harness assumed a top-level FOR returned a raw list and reused
the historical WAITFOR statement. The former gave NONE and the latter failed
host resolution before subscription. The final cases use explicit RETURN
expressions to inspect the raw list and timed event outcomes. These checks
do not cover public engine materialization or Result.Next.
