# Where the traversal ends

**The caught loop needs a traversal guard. A general execution ledger adds no benefit to this release boundary.** With an inner failure and `LIMIT 1`, both stock VMs still held the cursor when the next FQL callback ran. All three candidates had already released it. The outer loop continued to use its own cursor. Every program returned the expected answer.

## Matched FQL controls

The [comparison fixture](testdata/guards/comparison_test.txt) supplies the same producer, FQL and observation points to all five VMs. The candidate build changes one expectation constant. Both the legacy `Iterate` method and the declared fresh factory return the same type of instrumented cursor. Every VM reads once, invokes the failing callback once and gives the following callback an empty list. That callback returns its length, zero.

| Compiled path | Open used | Releases by next callback | By Run return | After result and VM close |
| --- | --- | ---: | ---: | ---: |
| Main and teardown, caught body failure | Legacy | 1 | 1 | 1 |
| Main and teardown, same with LIMIT 1 | Legacy | 0 | 0 | 1 |
| A, B and C, either program | Declared fresh factory | 1 | 1 | 1 |

The VM consulted the grant once in every case. Only the candidates invoked the factory. Delaying cleanup to the end of a raw result can hold scarce resources through unrelated work. Counting releases only at the last observation hides this difference.

A second control counts calls to a loan's legacy `ResourceID` accessor. The ordinary callback returns its argument. For the nested case, FQL stores the same value in an array and through a UDF in an object. The table gives the range across None, Basic and Full. A counter records accessor use, so this control detects that specific classification path. Source inspection of the [common transform](testdata/guards/main.go) and [register operations](testdata/guards/registers.txt) covers the rest of the register path.

| Raw VM | Direct echo identity reads | Echo releases | Nested identity reads | Nested releases |
| --- | ---: | ---: | ---: | ---: |
| [Main](evidence/guards/main.txt) | 3–4 | 1 | 4–5 | 0 |
| [Teardown](evidence/guards/feature.txt) | 2–3 | 1 | 4–5 | 0 |
| [A](evidence/guards/A.txt), [B](evidence/guards/B.txt), [C](evidence/guards/C.txt) | 0 | 0 | 0 | 0 |

## Guard implementation and adversarial checks

The experiment removes legacy ownership inference from register and cell writes, container insertion, UDF entry, return and tail replacement, raw root capture and automatic frame teardown. Dormant fields and legacy APIs remain for compatibility with the pinned test sources. Those fields still contribute to structure size. The experiment does not establish the best achievable memory layout.

- The [cursor opener](testdata/guards/cursor.txt) treats undeclared iterators and declared loans as borrowed. A declared fresh grant is resolved once. The runtime opens its private cursor under a short-lived admission context. The cursor remains settleable after that context expires. A uses operation-local accounting. B and C share the run's account. At limit one, A starts the inner factory while the outer cursor is active. B and C reject it before entry. The outer cursor closes once in all three. These are different guarantees.
- The [guard stack](testdata/guards/guards.txt) records frame depth, register and the interval from open to the first matching CLOSE instruction. It consumes a guard before release. A same-frame catch drops only the traversals it exits. Protected UDF recovery drops exited frames. Pending cleanup failures survive recovery. In the caught LIMIT test with a failed release, the first raw close reports that failure and the second returns nil. Terminal failures preserve a read or cancellation cause together with the close error or recovered panic. [Assertions](testdata/guards/guards_test.txt)
- A [subscription](testdata/guards/stream.txt) and its reading cursor share one settlement. A borrowed subscription returns the expected event without subscribing again or closing the lender. Grouped WAITFOR setup still runs concurrently. One factory waits for the other to start. On sibling failure the first returns a successful subscription *after* cancellation. Both starts finish before Run returns. The two physical release counts at that point are 1/1 on success, 1/0 on the second factory's failure and 1/1 on external cancellation. The successful ALL case also checks declaration order. [Wait and budget assertions](testdata/guards/wait_test.txt)
- These checks use deterministic Go providers. The FQL loops exercise compiler output at all three optimization levels. The scope lookup scans bytecode once per fresh open or wait. It assumes structured compiler output and matching cleanup registers. It has no proof for arbitrary jumps, reused registers across ambiguous regions or alternate cleanup blocks. A missing matching CLOSE falls back to frame or terminal unwind. The tests do not independently qualify tail-call traversal exits, user-defined collectors, stream providers that ignore cancellation, or every debugger stop. A production design would need verified exit information for forms where this reconstruction fails.

## Counterexample through an ordinary callback

**Legacy helpers can still close a loan.** The [negative control](testdata/guards/helper_test.txt) passes a caller-owned closable self-iterator to a native callback which calls `runtime.ForEach`. On [main](evidence/guards/main-helper.txt), [teardown](evidence/guards/feature-helper.txt), [A](evidence/guards/A-helper.txt), [B](evidence/guards/B-helper.txt) and [C](evidence/guards/C-helper.txt), FQL returns 7. With an undeclared iterator, the helper physically releases the source once before the callback returns. With a declared borrowed grant, the helper leaves the lender untouched. Neither the VM nor the result adds another release.

This follows the alpha helper's legacy rule for undeclared closable iterators. The candidate FQL loop instead assumes an undeclared loan. The same undeclared implementation cannot count on uniform treatment across these consumers. The test passes by observing this discrepancy. No candidate earns a global loan-protection claim. Require an explicit grant at ambiguous boundaries and audit consumers before any cutover. Conversely, an undeclared producer that intended a fresh closable cursor would leak on the experimental loop path.

## Replay

From the bundle in a checkout with the pinned Git objects and cached modules, use a fresh export directory. The candidate transform installs the guard tests. The two stock exports receive only the comparison test before the shared checks. Run the negative control separately on all five exports.

```sh
set -eu
repo=$(git rev-parse --show-toplevel)
out=$(mktemp -d)
export GOWORK=off GOMAXPROCS=3
for mode in main feature A B C
do
    dest="$out/$mode"
    go run testdata/build/main.go "$repo" "$dest" "$mode"
    case "$mode" in
        main|feature)
            cp testdata/guards/comparison_test.txt "$dest/pkg/vm/xa_comparison_test.go"
            ;;
    esac
    filter='^TestXA1Guard|^TestWaitForSubscriptionClosesOnce$'
    (cd "$dest" && go test -mod=readonly ./pkg/vm -count=1 -run "$filter" -v -timeout 30s)
    case "$mode" in
        A|B|C)
            (cd "$dest" && go test -mod=readonly -race ./pkg/vm -run "$filter" -count=3 -timeout 90s)
            ;;
    esac
    cp testdata/guards/helper_test.txt "$dest/pkg/vm/xa_helper_test.go"
    (cd "$dest" && go test -mod=readonly ./pkg/vm -run '^TestXA1LegacyForEach$' -v -count=1 -timeout 30s)
done
```

The local runs used Go 1.27.4 on Darwin arm64. The guard filter passed 63 experimental cases per candidate, 12 matched cases per stock VM and the existing singular WAITFOR tests on all five. The same candidate filter passed three repetitions under the race detector for [A](evidence/guards/A-race.txt), [B](evidence/guards/B-race.txt) and [C](evidence/guards/C-race.txt). The separate helper control passed six observations per VM without the race detector. Later test insertion and formatting of the common transform leave guard behavior unchanged. These counts cover the listed paths only. Stock tests asserting legacy ownership transfers would conflict with this research branch's disposable overlays.
