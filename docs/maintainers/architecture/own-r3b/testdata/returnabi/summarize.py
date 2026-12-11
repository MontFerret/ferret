"""Summarize and validate all paired samples from campaign.go."""
import re
import statistics
import sys

header = re.compile(r"round ([1-4]) mode (outcome|value)")
record = re.compile(
    r"^(BenchmarkR3ABI\S+)\s+\d+\s+(\d+(?:\.\d+)?) ns/op\s+(\d+) B/op\s+(\d+) allocs/op$"
)
samples = {}
order = []
for line in sys.stdin:
    line = " ".join(line.split())
    if match := header.fullmatch(line):
        round_number, mode = int(match[1]), match[2]
        order.append((round_number, mode))
    elif match := record.fullmatch(line):
        key = match[1], mode, round_number
        if key in samples:
            raise ValueError(f"duplicate {key}")
        samples[key] = tuple(float(match[i]) for i in range(2, 5))
    elif line.startswith("BenchmarkR3ABI"):
        raise ValueError(f"malformed record {line}")

expected_order = [
    (n, mode)
    for n in range(1, 5)
    for mode in (("outcome", "value") if n % 2 else ("value", "outcome"))
]
if order != expected_order:
    raise ValueError(f"unexpected order {order}")
names = sorted({bench for bench, _, _ in samples})
if len(names) != 18 or len(samples) != 144:
    raise ValueError(f"unexpected sample count {len(names)} cohorts, {len(samples)} samples")

print("cohort\tmode\tns_median\tns_min\tns_max\tbytes_median\tallocs_median\tpaired_value_ns_delta_pct")
for name in names:
    outcome, value = (
        [samples[name, mode, n] for n in range(1, 5)]
        for mode in ("outcome", "value")
    )
    delta = statistics.median(100 * (right[0] / left[0] - 1) for left, right in zip(outcome, value))
    for mode, rows in (("outcome", outcome), ("value", value)):
        ns, sizes, allocs = zip(*rows)
        if "/every0" in name and set(allocs) != {2}:
            raise ValueError(f"ordinary allocation regression {name}, {mode}, {allocs}")
        # A four-sample median can end in .5 even for six-digit measurements.
        fields = [
            name.removeprefix("BenchmarkR3ABI"), mode, f"{statistics.median(ns):.12g}",
            f"{min(ns):.12g}", f"{max(ns):.12g}", f"{statistics.median(sizes):.12g}",
            f"{statistics.median(allocs):.12g}", f"{delta:+.2f}" if mode == "value" else "-",
        ]
        print("\t".join(fields))
