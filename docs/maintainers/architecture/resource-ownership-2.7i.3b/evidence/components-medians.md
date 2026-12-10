# components medians

Cells: ns/op / B/op / allocs/op. Full uncertainty: corresponding benchstat logs.

| Workload | pooled |
| --- | ---: |
| ResearchComponent/AtomicStoreCAS | 4.679 / 0 / 0 |
| ResearchComponent/BoxPointer | 14.895 / 24 / 1 |
| ResearchComponent/BoxValue | 20.110 / 24 / 1 |
| ResearchComponent/CallPass | 2.407 / 0 / 0 |
| ResearchComponent/Defer | 2.419 / 0 / 0 |
| ResearchComponent/GoPass | 2.108 / 0 / 0 |
| ResearchComponent/Identity | 10.940 / 8 / 1 |
| ResearchComponent/InvokeRevoke | 55.710 / 72 / 2 |
| ResearchComponent/Occurrence | 53.295 / 56 / 3 |
| ResearchComponent/PermitRevoke | 31.315 / 48 / 1 |
| ResearchComponent/Plain | 2.106 / 0 / 0 |
| ResearchComponent/PrivateReserveCancel | 180.500 / 240 / 5 |
| ResearchComponent/ResourceAdoptSettle | 160.050 / 152 / 4 |
| ResearchComponent/ResourceNewClose | 29.855 / 48 / 1 |
| ResearchComponent/ScopeLookup | 3.019 / 0 / 0 |
| ResearchComponent/ScopeNewSeal | 22.760 / 48 / 1 |
| ResearchComponent/Wrapper | 20.575 / 16 / 1 |
| ResearchLifecycle/separate/consulted | 107.100 / 144 / 4 |
| ResearchLifecycle/separate/untouched | 100.930 / 144 / 4 |
| ResearchLifecycle/shared/consulted | 66.495 / 128 / 3 |
| ResearchLifecycle/shared/untouched | 47.770 / 80 / 2 |
