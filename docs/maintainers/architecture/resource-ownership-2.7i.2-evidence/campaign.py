#!/usr/bin/env python3
"""Run precompiled equivalent fixtures: campaign.py BINARY_DIR OUTPUT_DIR."""
import itertools
import pathlib
import subprocess
import sys

binaries, output = map(pathlib.Path, sys.argv[1:])
output.mkdir(parents=True, exist_ok=True)
selections = [
    ('vm', '^BenchmarkCancellationSafepoint$/^(StraightLine|HostCallSequence|IteratorLoop)$/^Background$'),
    ('vm', '^Benchmark(CallContext(HostLoop|BorrowedHostLoop)|DetachedResultCleanup)$'),
    ('vm', '^BenchmarkPoolAcquireRelease$/^(Reuse|Dispose)$'),
    ('engine', '^BenchmarkSessionRun$'),
    ('materialization', '^BenchmarkProductionMaterialization$/^json$/^scalar$'),
]
for round_number, order in enumerate(itertools.permutations(('original', 'reviewed', 'final')), 1):
    for revision in order:
        for package, selector in selections:
            command = ['taskset', '-c', '2', str(binaries / f'{revision}-{package}.test'),
                       '-test.run=^$', '-test.bench=' + selector, '-test.benchmem',
                       '-test.benchtime=1s', '-test.cpu=1', '-test.count=1']
            with (output / 'commands.txt').open('a') as log:
                log.write(f'round={round_number} revision={revision} command={command!r}\n')
            with (output / f'{revision}.txt').open('a') as samples:
                subprocess.run(command, stdout=samples, stderr=subprocess.STDOUT, check=True)
    print(f'completed round {round_number}', flush=True)
