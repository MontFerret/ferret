# Synthetic return graph

Run these commands in the directory containing the three `graph_*_test.go` files. In the combined package replace the file glob with `.`.

```sh
go test -cpu=1 -count=1 -run '^TestGraph' -v graph_*_test.go
go test -race -cpu=1 -count=1 -run '^TestGraph' graph_*_test.go
go test -cpu=1 -count=10 -run '^$' -bench '^BenchmarkGraph$' -benchmem -benchtime=100ms graph_*_test.go
go test -cpu=1 -count=5 -run '^TestGraphRetention$' -v graph_*_test.go
```

The smoke check used Go 1.27.4 on darwin/arm64, Apple M2 Max, a private build cache, one sample and 10 ms per benchmark. The longer commands above are for replay. Keep the heap probe separate from timings and race instrumentation when reporting data.

## Timing boundary

Each operation creates a fresh provider, a batch of distinct lease objects and a dense chain of nodes and edge indices. It hands off the result, requests provider shutdown, reads the known leaf directly, closes the result and checks the value, release count and provider shutdown. The batch initially holds as many open leases as the case name gives. Only the last one appears in the chain, or none for an empty batch. Construction, policy-specific work and teardown are all timed. No separate scan to locate the leaf is charged to the consumer.

- With 16 nodes, compare 1 and 1,024 sources. With one source, compare 16 and 10,000 nodes. The empty batch with 10,000 nodes exercises the G bypass.
- R transfers the entire batch slice to the result.
- P receives the exact export list from the producer, who already knows which object it put at the leaf. The timer includes creating the exported reference and draining the provider batch. No discovery, synchronization or search cost is assumed. The independent worker test adds a second pin on the same lease.
- G marks reachable lease objects through declared edges using a visited bitmap keyed by stable node index and an iterative stack. It compacts the batch in place and clears the unused tail. Capacity survives until result close. Unknown edges preserve the entire batch without reading the hidden part. The shared cycle and opaque cases run only as correctness checks.

## Interpretation limits

All variants share one in-memory layout including mark and reference fields. Each lease belongs to one batch and has an infallible final release. The provider tracks outstanding leases and stays usable until all pins are dropped. Pins use a shared counter and rely on balanced drops. The model omits locking, independent pin identity checks, failure routing, real callbacks and a VM. Benchmark data describe the full synthetic operation. They cannot isolate individual phase costs or estimate the cost of discovering exports in ordinary programs.

The mutation test deliberately hides an object during selection, then installs its view afterward. It expects a stale read from G and P with no declared export. R keeps the object alive until result close. The test demonstrates the dependence on stable edges or accurate export signals.

The heap probe forces GC before creation, with an open result and after closing that same reachable result. It keeps provider and result roots through the last sample. The provider has counters only and retains no registry. A released object's payload remains attached to it so a stale reference can still retain the allocation. Each log reports the baseline and signed live Go heap deltas for 1,024 leases and 16 nodes, with either zero or 16 KiB per lease. Allow for runtime noise, including small negative deltas. The probe does not measure resident memory or the cost of an actual provider.
