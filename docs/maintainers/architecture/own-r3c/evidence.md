# What the experiments establish

## Behavioral controls

[VM probes](testdata/probes_test.txt) · [Deterministic provider](testdata/provider_test.txt) · [Ordinary run](evidence/probes.txt) · [Race run](evidence/race.txt) · [External module](evidence/author.txt) · [Stock tests](evidence/stock.txt) · [Downstream drivers](evidence/html.txt)

| Probe | Discriminating observation |
| --- | --- |
| Native and FQL | Stock native object and array implementations return 7 under candidate dispatch with no managed owner. The remote getter opens once. The nested scalar projection still keeps its backing until disposal. A true closable lender returned through a borrowed member register keeps identity, incurs no charge and receives zero closes. |
| Lazy mixed collection and query | `children` returns a lazy List. Index zero lends, index one opens. QUERY returns a native list containing a loan and a nested pair of aliases. One canonical grant protects both aliases. A copied acquisition cannot close it while owned. Repeated result close releases once. |
| Iterator and RowBudget | The opt-in source supplies an immediate iterator. Two Next calls acquire stable rows and close in order 2, 1. At capacity one, row two fails before entry. Execution abort releases row one. EOF carries no grant. |
| Nested | VISIT returns a getter step via Native, or uses the equivalent AT helper. The callback sees no CallContext or managed owner at entry. Inside one returned operation, a second open fails at capacity one. The retained scope fails after return. A host object carrying a hidden step passes unchanged through identity with zero opens. |
| DirectAndAdmission, Lookup and NonValueStream | Stock arrays.At reaches a rejecting method. Missing owner, canceled work, exhaustion and stale access are distinct. A present None and absence survive lookup. Typed resolution can open a non-Value stream without boxing it as runtime data. A rejected second request returns no stream. |
| PartialAndPublication | At capacity one the second factory never starts. A second factory failing or panicking after partial creation rolls itself back before private drain releases the first. A storing sink observes published views. Its error leaves both alive until outer disposal. Earlier R3b controls exercise protected recovery and panic. |
| Results | Two runs on one VM bind separate charged leases to a simulated shared domain. Closing either first keeps the sibling readable. A generation change then invalidates the sibling, whose disposal still participates in the single physical teardown. |
| DetachedCodec | [Custom encoder](testdata/codec_test.txt) declines plain use. Explicit conversion against an initially empty result opens once, encodes the scalar through JSON, then fails after a prefix. An already-full result refuses before writing. Retrying conversion fails. Raw Close drains the sole charge in both cases. This exercises a proposed driver, outside the production encoder registry. |
| StandaloneControl | With a full operation, stock OpenCursor on plain context enters anyway. The typed factory adapter enforces the original limit, then succeeds after settlement. This negative control exposes a real migration requirement. |

**Control boundaries.** The candidate retains the stock register/frame machinery. TestR3bLegacyLoan still expects one erroneous close of a closable lender returned by a native call. Member-load survival cannot qualify arbitrary loan paths. The provider model uses ordinary Go views distinct from its canonical rights. It intentionally models independent leases and a stable cursor, neither of which is implied by an HTML interface. The mock source embeds an array for List conformance and exercises selected methods only. Its other inherited methods are not a complete provider implementation.

## Ordinary dispatch measurements

Apple M2 Max, darwin/arm64, Go 1.27.4, one test CPU. [Workload](testdata/bench.txt) · [Pre-change samples](evidence/before.txt) · [Campaign](testdata/campaign.go) · [Raw](evidence/bench.txt) · [Summary](evidence/medians.tsv) · [Replay](evidence/replay.txt) · [Replay summary](evidence/replay.tsv)

Each cell times one warm VM run, result check and close with 8 or 128 operations, compiled at optimization None. The object is a native parameter, fast is a VM-created object, index is a native array parameter, iteration returns a buffered list, and host calls a fixed-arity identity. Compilation and environment construction are outside timing. Stock uses real dispatch. Outcome is the previous experimental callback path. Candidate adds the opt-in checks. The ordinary workload is identical. Each campaign uses six permutations of the three prebuilt binaries and 150 ms per benchmark. Each has 228 measurements and 38 summary rows. Changes are medians of the six within-round ratios, so dividing the displayed medians need not reproduce them.

| Workload | Initial stock / Outcome / candidate ns | Paired change vs Outcome, initial / replay | Candidate B / allocs in both |
| --- | ---: | ---: | ---: |
| Object 8 | 549.9 / 603.8 / 598.7 | −1.13% / +1.72% | 208 / 9 |
| Object 128 | 6559 / 6607 / 6563 | −0.11% / −0.18% | 2128 / 129 |
| Fast 8 | 349 / 400.3 / 398.65 | −0.98% / +0.09% | 160 / 3 |
| Fast 128 | 1969 / 2109.5 / 2112 | −0.71% / −0.89% | 160 / 3 |
| Index 8 | 374.15 / 438.5 / 433.65 | −0.97% / −0.53% | 80 / 1 |
| Index 128 | 2747.5 / 2923 / 2796 | −4.32% / +2.17% | 80 / 1 |
| Iteration 8 | 747.25 / 810.85 / 806.35 | −0.79% / +0.51% | 456 / 6 |
| Iteration 128 | 6937 / 6981.5 / 7057 | +1.05% / +0.15% | 4424 / 9 |
| Host 8 | 423.75 / 491.95 / 492.2 | +0.31% / +0.81% | 104 / 2 |
| Host 128 | 3069.5 / 3333 / 3416 | +2.92% / −0.70% | 104 / 2 |

**Allocation result.** Every ordinary row matched Outcome in both bytes and allocations. Stock had the same allocation counts but used 16 fewer bytes per query. The earlier overlay adds a detached owner/capacity pair to Result even for scalar runs. The increment is fixed across sizes. Ordinary Object already allocates per access on stock. No claim of zero total query allocation follows.

**Timing limits.** The initial 128-call candidate host maximum was 6,600 ns and iteration reached 9,905 ns. The replay maxima were 3,720 and 7,605 ns. The index and host changes versus Outcome reversed sign. Relative to stock, eight-operation candidate medians of paired changes were +8.14% to +16.15% initially and +7.85% to +16.69% on replay. At 128 host calls the changes were +12.03% and +14.06%. Both experimental builds pay the earlier run wrapper, context projection, experimental registry and result costs. The stock gap warrants integrated investigation. No single component attribution or production threshold follows from these short runs.

**Final rebuild.** After separating the stock benchmark helper, formatting the Go inputs and adding test-only controls, a [third six-round run](evidence/final.txt) on rebuilt binaries reproduced the ordinary allocation result. [Final summary](evidence/final.tsv) shows paired changes versus Outcome ranging from −2.79% to +0.96%. The 128-call host path measured −0.95% versus Outcome and +11.01% versus stock. The shorter 20 ms build smoke checks were only for benchmark execution. Some rounded byte counts differed by one byte in those checks. All three 150 ms campaigns have identical ordinary byte and allocation counts per mode and workload.

## Author and provider costs

[Component definitions](testdata/components_test.txt) · [Compiler excerpts](evidence/compiler.txt)

| Component | Initial / replay median ns | B / allocs |
| --- | ---: | ---: |
| Plain local Get | 3.65 / 3.64 | 0 / 0 |
| Optional dispatch on the same local getter | 6.71 / 6.70 | 0 / 0 |
| Opted-in immediate parent loan | 8.81 / 8.83 | 0 / 0 |
| Construct captured child request | 42.38 / 42.15 | 32 / 2 |
| Bind an escaping view to an existing generation | 25.11 / 24.48 | 32 / 1 |
| Cached operation with no open | 168.95 / 169.70 | 184 / 5 |
| Same operation with one prebuilt nested step | 171.55 / 171.35 | 184 / 5 |
| Private simulated lease and settlement | 544.60 / 540.35 | 528 / 14 |

The component loop includes selection and a result sink. The scoped measurements reuse an execution account. The lease row includes simulated bookkeeping. View binding excludes provider startup and I/O. The nested row prices resolution of an already constructed step, without a second factory. A managed cursor wrapper and captured producer can escape. Compiler excerpts show where call sites enter the resolver and where the wrapper allocates. In the [dispatch edits](testdata/dispatch.txt) exact native Array and Object skip producer selection, FastObject retains the shape path, and [loop dispatch](testdata/runner.txt) checks once per source. The existing array iterator remains unchanged per row. No managed scope, permit, atomic scope load or account lock is reached on those native paths. This conclusion follows from control flow plus the empty-owner witnesses, with no claim about unrelated Go runtime synchronization.

For qualification, repeat on real registry, mixed shapes, wrappers, codecs, concurrent execution and sustained provider loads. Independently measure retained remote objects, final physical cleanup, contention, peak charges and behavior at exhaustion. The current experiments establish no production budget default.
