# Reproducing OWN.R3a

The published branch contains research documents, evidence, Go tooling and test inputs. Go's overlay loader maps the inputs into pkg/vm for a single build, including experimental normal/debug handoff and raw-result disposal. All three builds use their checkout's actual VM. Production Run, session APIs and resource discovery are unchanged in the repository.

Use Go 1.27.4 to reproduce the recorded Darwin/arm64 samples. Create fresh checkouts of `8a2f8ac06c404919aff0ca89d48bde1334ccfcca` (historical) and `7ddea06439c4110e5ae54be0cfb09849d267fc7b` (integration). The research checkout at R3 contains the identical integration code. Set `old`, `base` and `bundle` to the absolute paths of the two checkouts and this bundle. Compiler output and overlays go to a fresh temporary directory. The working directories must have access to their Go dependencies. No remote qualification is required.

```sh
out=$(mktemp -d)
cd "$bundle"
R3A_COLD=1 go run testdata/campaign.go "$old" "$base" "$out"
go run testdata/medians.go "$out/dispatch.txt" > "$out/medians.tsv"
```

The runner validates the tracked pkg tree and Go module files against each pinned commit, builds three test binaries and rotates the five workload variants serially. The historical template substitutes the original context.Context; integration substitutes runtime.CallContext. Exact, S and C share the experiment binary. The template checks its expected insertion points and includes no repository-level build tag. The full command for each variant is in [the runner](testdata/campaign.go). A median is the third of five independently sorted observations per metric. The ns/call column divides total query time by the number of calls; it includes run and disposal. [Raw output](evidence/dispatch.txt) · [Summary](evidence/medians.tsv)

```sh
cd "$base"
go test -overlay "$out/experiment/overlay.json" -run '^TestR3' -v -count=1 -cpu=1 ./pkg/vm
go test -race -overlay "$out/experiment/overlay.json" -run '^TestR3' -skip '^TestR3Heap$' -v -count=3 ./pkg/vm
go test -count=1 -run '^(TestCallContextAfterFunc|TestCallContextWithoutAfterFunc|TestAcquireRevokedWorkerRetainsChargeDuringRollback|TestMaterializerAdmission|TestOverlappingDetachedResults|TestLateMaterializerFactoryRollsBack)$' ./pkg/internal/invocation ./pkg/internal/materialization ./pkg/sdk
"$out/experiment/vm.test" -test.run '^$' -test.bench '^BenchmarkR3(Setup|Descriptor)$' -test.cpu=1 -test.benchmem -test.benchtime=200ms -test.count=5
go test -c -gcflags='github.com/MontFerret/ferret/v2/pkg/vm=-m=2' -overlay "$out/experiment/overlay.json" -o "$out/escape.test" ./pkg/vm 2>"$out/escape.txt"
```

Run the heap probes with one CPU and without race instrumentation. The race run excludes the heap sampler and repeats every other research test three times. The control packages exercise existing optional AfterFunc support, blocked rollback, overlapping results and detached materialization. [Behavior and heap](evidence/probes.txt) · [Race results](evidence/race.txt) · [Components](evidence/components.txt) · [Selected escape diagnostics](evidence/escape.txt)

Cold binding uses a separate test so full registration and VM construction are charged on each iteration. Run each binary serially. The archived samples include 5 × 100 ms per variant. R3A_COLD=1 already includes this fixture in the campaign binaries; the commands below also reproduce it independently.

```sh
for variant in historical integration experiment
do
  root="$base"
  if [ "$variant" = historical ]; then root="$old"; fi
  (cd "$bundle" && R3A_COLD=1 go run testdata/overlay.go "$root" "$out/cold-$variant" "$variant") || exit 1
  (cd "$root" && go test -c -overlay "$out/cold-$variant/overlay.json" -o "$out/cold-$variant/vm.test" ./pkg/vm) || exit 1
  "$out/cold-$variant/vm.test" -test.run '^$' -test.bench '^BenchmarkR3ColdBinding$' -test.benchmem -test.benchtime=100ms -test.cpu=1 -test.count=5 || exit 1
done
```

From the published research checkout, type-check the external author sketches and reproduce the stdlib inventory. The first command is compile-only. The declarations search counts same-line signatures, including helpers. It excludes methods and test files. The final search for direct acquisition calls returns no matches at this revision.

```sh
go test -run '^$' ./docs/maintainers/architecture/own-r3a/testdata/api
rg -l 'runtime\.CallContext' pkg/stdlib -g '*.go' -g '!*_test.go' | wc -l
rg -N '^(func [^(]+\([^)]*runtime\.CallContext)' pkg/stdlib -g '*.go' -g '!*_test.go' | wc -l
rg -n 'sdk\.Acquire|\.Adopt\(' pkg/stdlib -g '*.go' -g '!*_test.go'
```

The experiments deliberately use a narrow dispatcher and physical test providers. They establish who can acquire and which ordinary costs scale with call count in those implementations. They do not measure production-wide migration, continued admission from arbitrary async tasks, the default budget, contention under real I/O, or the full native/codec/debug qualification suite. The 275 historical leaves remain pinned requirements evidence. [OWN.R3 qualification handoff](../own-r3/qualification.md)


## Review and verification

The independent review used the staged research diff against `808b4cf89263a925f2d7cfb78b2cf9617487c579` and that revision's REVIEW.md. It reproduced the initial 70 medians and identified three lifecycle gaps: admission during the interval between a completed run and disposal, deferred materialization of a previously empty scalar result, and loss of a distinct operation's cancellation cause. The revised overlay moves handoff to normal/debug return, attaches the inherited capacity to every raw result, and preserves cancellation causes. The downstream private cursor example now returns a detached Boolean. The dispatch, cold binding, component, heap, semantic and race evidence here uses the revised protocol. Thresholds for a production rollout and hosted qualification remain for a later decision.
