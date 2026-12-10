# defer-ablation medians

Cells: ns/op / B/op / allocs/op. Full uncertainty: corresponding benchstat logs.

| Workload | two-word | frame | frame-merged |
| --- | ---: | ---: | ---: |
| CallContextBorrowedHostLoop | 13486.000 / 4280 / 261 | 17981.000 / 4288 / 262 | 14096.500 / 4288 / 262 |
| CallContextHostLoop | 12697.500 / 4280 / 261 | 17360.000 / 4288 / 262 | 13332.500 / 4288 / 262 |
| CancellationSafepoint/HostCallSequence/Background | 3061.500 / 1112 / 66 | 5055.500 / 1120 / 67 | 3352.000 / 1120 / 67 |
