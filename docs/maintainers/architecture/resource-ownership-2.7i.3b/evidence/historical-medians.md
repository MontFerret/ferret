# historical medians

Cells: ns/op / B/op / allocs/op. Full uncertainty: corresponding benchstat logs.

| Workload | original | reviewed | task1 | batched |
| --- | ---: | ---: | ---: | ---: |
| CallContextBorrowedHostLoop | 10443.500 / 2168 / 132 | 12908.000 / 4296 / 137 | 12975.000 / 4296 / 137 | 12537.000 / 3304 / 141 |
| CallContextHostLoop | 9305.000 / 2184 / 133 | 12455.500 / 4296 / 137 | 12651.000 / 4296 / 137 | 12170.500 / 3304 / 141 |
| CancellationSafepoint/HostCallSequence/Background | 1254.000 / 24 / 1 | 2886.000 / 1128 / 4 | 2927.000 / 1128 / 3 | 2901.500 / 648 / 6 |
| CancellationSafepoint/IteratorLoop/Background | 37479.500 / 12392 / 1540 | 37275.000 / 12392 / 1540 | 37322.000 / 12392 / 1540 | 38077.500 / 12392 / 1540 |
| CancellationSafepoint/StraightLine/Background | 2952.500 / 0 / 0 | 2558.000 / 0 / 0 | 2575.500 / 0 / 0 | 2563.000 / 0 / 0 |
| DetachedResultCleanup | 133.900 / 56 / 2 | 147.600 / 56 / 2 | 147.100 / 56 / 2 | 145.500 / 56 / 2 |
| PoolAcquireRelease/Dispose | 758.850 / 2320 / 20 | 797.800 / 2384 / 20 | 793.300 / 2384 / 20 | 789.400 / 2384 / 20 |
| PoolAcquireRelease/Reuse | 31.430 / 0 / 0 | 34.380 / 0 / 0 | 34.205 / 0 / 0 | 34.125 / 0 / 0 |
| ProductionMaterialization/json/scalar | 568.750 / 424 / 9 | 630.050 / 504 / 10 | 640.250 / 520 / 10 | 648.900 / 552 / 10 |
| SessionRun/after_failure | 1798.000 / 1584 / 29 | 2135.500 / 1904 / 34 | 2127.000 / 1872 / 34 | 2111.500 / 1904 / 34 |
| SessionRun/after_success | 1599.500 / 1464 / 25 | 1930.500 / 1784 / 30 | 1924.000 / 1752 / 30 | 1922.000 / 1784 / 30 |
| SessionRun/before_replacement | 1621.000 / 1464 / 25 | 1961.500 / 1832 / 31 | 1950.000 / 1776 / 31 | 1970.000 / 1808 / 31 |
| SessionRun/no_hook | 1593.500 / 1464 / 25 | 1792.500 / 1640 / 27 | 1765.000 / 1656 / 27 | 1792.500 / 1688 / 27 |
