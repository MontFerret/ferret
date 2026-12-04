# Benchmark environment cohorts

## State model and migration

Each suite owns its immutable candidate measurements and its state file under
`dev/bench/monitor/v1`. The environment cohort is the existing fingerprint
of the Go version, OS, architecture, CPU model, logical CPUs, GOMAXPROCS,
runner image family, measurement settings and policy epoch. Image revision is
recorded as evidence and excluded from the fingerprint. GitHub can assign
different CPU models to jobs with the same runner label.

| State | Identity and behavior |
| --- | --- |
| Measurement reuse | Suite, cohort and commit identify a complete observation. Retries reuse its original acquisition. |
| Workload qualification | The first successful suite inventory and reviewed policy identify eligible benchmark methodologies across cohorts. |
| Previous and stable | Each cohort has independent previous-successful and stable-release references. |
| Accepted | Version 2 of the Accepted field maps cohort to benchmark to immutable measurement ID. Only suite bootstrap or protected maintenance writes an entry. |
| Confirmation | Requests reference both immutable measurements. Checkpoints survive an incompatible runner. Complete families use the existing paired test and Holm correction. |
| Findings | A finding already includes the cohort and method in its identity. Family issues aggregate independently labeled findings. |
| Charts | A suite entry point lists cohort datasets and legacy history. Each cohort retains its latest 20 observations. |

The reader converts a legacy flat accepted map in memory. For each entry it
resolves the immutable candidate, validates the suite, benchmark, methodology
and environment, and files the exact ID under its original cohort. A missing
or invalid reference stops the operation. Mutable state is reread under the
shared Pages writer queue. The writer commits the migrated state alongside
its publication, retaining all unrelated references, evidence and audit
files. A legacy binary cannot decode the versioned Accepted field. Retry a
pre-upgrade job that encounters this format using a current monitoring run.

Only uniquely attributable historical chart points move into a cohort dataset.
The lookup uses suite, full commit and scheduled timestamp. Points without
such provenance remain in explicitly labeled legacy history.

## Onboard an additional runner environment

On December 3 the unit suite accepted 1,399 AMD EPYC 9V74 measurements. On
December 4 an Intel Xeon 6975P-C ran the same qualified workloads. The first
Intel observation supplies chart history and a previous-successful reference.
A later Intel run can be screened against it. An AMD runner continues to use
its original accepted references. The summary counts available references and
workloads actually screened this publication separately. A reused commit can
have accepted coverage and zero fresh comparisons. Cached publications and
late stable-release jobs mark historical previous-successful coverage as
**Not reassessed**. For a cached candidate, the screening artifact’s
`screening-details.md` lists each unqualified workload and its reason,
including methodology changes. When a job reuses the cohort’s published
stable release, its summary identifies the tag, commit, and original
measurement and reports zero fresh comparisons.

1. Dispatch **Benchmark baseline maintenance** from `main`. Choose
   `establish-missing`, run `47289740535-1`, suite `unit`, and provide the
   reason for onboarding Intel. Leave the series input empty.
2. Inspect the **Preview eligible and excluded benchmarks** job and download
   its `baseline-preview` artifact. Its decisions derive from that successful
   measurement, the reviewed workload qualification, and the latest methods
   observed in that cohort. For the December 4 snapshot, expect 1,399 eligible
   Intel workloads. Already accepted, unqualified, and incompatible workloads
   appear with exclusion reasons.
3. Approve the protected Environment deployment after reviewing the preview.
   The queued writer rechecks the selection against current Pages state and current main qualification policy. A
   changed selection requires a fresh dispatch and approval. A successful
   operation commits the cohort references and audit together. The audit
   identifies the measurement, old and new references, environment, requester,
   approver and reason. An approval with zero eligible workloads records the
   exclusions in the audit. Retrying the same dispatch replays that decision.
   Start a new dispatch to evaluate eligibility after a later measurement or
   policy change.
4. Open the unit chart and choose the CPU and settings in **Benchmark
   environment**. Each selection has an independent 20-observation window.
   Choose **Legacy history** to view points whose runner could not be verified.

For an intentional performance change, use `accept` with explicit benchmark
or family selectors and a compatible accepted reference. For a reviewed
methodology change, qualify the workload method in the benchmark policy and
use a named `reset`. These operations derive the environment from the chosen
measurement. Family regression issues identify each cohort's evidence.
A confirmation assigned to the wrong CPU waits for a compatible runner.
Its pending request and completed pairs remain available for a later run.

### Isolated December replay

Download the December 4 candidate artifacts for both suites using
`gh run download 47289740535 -p 'nightly-candidate-*' -D "$archive"`.
With the December 3 and 4 Pages commits in the local Git object store and the
pinned chart action checked out at `$action`, run:

```sh
BENCH_REPLAY_DEC4="$archive" BENCH_REPLAY_ACTION="$action" \
  go -C tools/benchmonitor test -run '^TestDecemberCohortReplay$' -count=1 -v
```

The replay exercises publication from the December 3 snapshot and migration
of the already published December 4 snapshot. It verifies all AMD references,
Intel onboarding, chart attribution, and the six pending integration checks in
temporary state. Normal CI uses the checked-in runner metadata and synthetic
measurements.
