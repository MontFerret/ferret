# Which provider lifetimes must survive an operation?

**An FQL-created SQLite handle and an outstanding CDP page both need a retirement point beyond the callback.** An application can supply a database for a run. That arrangement cannot explain how to retire a new transaction started by FQL on that same database. The direct test for ownership is what can still be used and what actually remains open.

## Contracts and smaller alternatives

The source here is [contrib at cc618dbf](https://github.com/MontFerret/contrib/tree/cc618dbf9eadf7afb92bfeee35d382f75c923342), the same external revision used in OWN.R3c. These are separate experiments. The browser used live local pages. SQLite ran real SQL against shared and private memory databases.

| Supported operation and consumer | End of the obligation | Smallest demonstrated mechanism |
| --- | --- | --- |
| [SQLite OPEN](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/db/sqlite/README.md) returns a connection for later statements. The [shipped query](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/tests/modules/db/sqlite/memory_query.fql) omits explicit close. | On failure, or by raw result close after success. A live raw handle needs the connection. Serialized handles carry only display text. | A provider can attach a typed database root to this lifetime. Lacking that root, an independent close obligation suffices. Requiring an application database or a new FQL close would change the contract. |
| BEGIN creates a [transaction](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/db/sqlite/core/transaction.go) used by later queries or a raw consumer. | Commit or rollback ends database work. Unfinished work must roll back during cleanup. An already-finished transaction accepts a subsequent close. | An owned [connection](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/db/sqlite/core/connection.go) already tracks children. A loan must survive, so the provider or Ferret must retain the outstanding transaction separately. |
| [SQLite](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/db/sqlite/core/query.go) and [Postgres](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/db/postgres/core/query.go) scan SQL rows into ordinary values. | The query function closes its rows. Neither implementation here supplies evidence for independently live row views. | Local release and copied data. Postgres was inspected only. |
| [HTTP GET](../../../../pkg/stdlib/io/net/http/get.go) returns a binary. [Memory HTML](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/web/html/drivers/memory/driver.go) parses a response into an in-memory DOM. | [Response conversion](../../../../pkg/net/http/helpers.go) or parsing closes the body. The embedding host retains its transport. | Operation-local close. Go keeps the bytes and DOM alive. Test the actual body separately from idle TCP connections. |
| [CDP page](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/web/html/drivers/cdp/page_lifecycle.go) backs a CSS query child. The child is consumed during raw inspection or encoding. | A view needs the originating document generation. Navigation can invalidate it before disposal. A [DOM subscription](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/web/html/drivers/cdp/dom/subscription.go) has its own close when waiting ends. | A standalone page close or a restricted [managed driver](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/web/html/drivers/cdp/options.go) per run retained until the last promised use. A node wrapper confers no independent lease. |

An explicit application close after each run can cover a known restricted browser deployment. Supplying all live values from Go, requiring manual transaction settlement on exceptional exits, converting a raw element to text early or requiring another close after result disposal all change caller duties or data. None is credited below. Retention through arbitrary callbacks or arbitrary use after the loan expires would require a provider guarantee beyond these contracts.

## SQLite physical witness

[Tests](testdata/providers/sqlite_test.go) use the same FQL under each VM. A newly opened connection creates a marker table in a uniquely named shared memory database. For loans the application creates it first. After raw close a separate connection reopens the URI and reads the schema. With no other connection, last close destroys the database. Usability of the original handle agreed with the table check in every case. Closing the VM did not change the outcome. The fixture explicitly cleans up remaining connections **after** observation and verifies disappearance.

| FQL result | Main and teardown after raw close | A, B and C after raw close | Required |
| --- | --- | --- | --- |
| `RETURN @db` | Live | Live | Live |
| `RETURN echo(@db)` | Gone | Live | Live |
| `RETURN db` after OPEN | Gone | Gone | Gone |
| `RETURN [db,{nested:db}]` after OPEN | Live | Gone | Gone |

Thus both a premature close and an unreleased database can be observed externally. Passing stock controls reproduce these two defects.

A second fixture holds an independent observer open through eight cases. FQL opens the database or borrows it, begins a transaction and inserts a row. Returning 7, failing a later query on a missing table, or returning the transaction for inspection all left zero committed rows after disposal. Explicit commit left one. The observer could write again. The raw transaction saw its own uncommitted row. Every application database stayed usable. Every fresh connection retired. The context remained live, ruling out a cancellation-induced rollback. Overlapping runs on one VM kept both transactions usable, including the survivor after VM close.

[Candidate A's SQLite adapter](testdata/providers/database_test.go) holds one typed provider root with lists of owned databases and transactions on loans. It searches its owned databases for the parent and counts starts conservatively up to 256 per serial lifetime. The connection tracks its own transactions. A therefore invokes one adapter release per pair and relies on the provider for child rollback. B and C separately charge and publish the database and transaction, with two adapter releases for an owned pair and one for a transaction on a loan. Counts in the logs cover only these adapter calls. Stock invokes its own closers directly. Provider rollback, commit, idempotent close and physical connection disposal are different events. B and C could also delegate children under a proven provider bound.

## Live browser, combined results and HTTP

- A [direct CDP control](testdata/providers/browser_test.go) opens a page, subscribes and closes a DOM stream, closes the element, then verifies its JSON. Navigation invalidates that old element. Closing the page and driver invalidates the replacement. The number of fixture targets at open, page close and driver close was **1 → 0 → 0** standalone and **1 → 1 → 0** with managed cleanup. [Raw control](evidence/providers/live-control.txt)
- [FQL](testdata/providers/live_test.go) uses `DOCUMENT` and `QUERY ONE` against a loopback HTML fixture. With two raw results the observed fixture targets were **1 → 2 → 1 → 0**. The first child was detached after the first close. The second still encoded as `"inside"` via raw materialization after VM destruction. Each result has its own page. A uses separate managed drivers. The other builds use standalone pages. These paths offer different cleanup mechanisms and do not establish shared-page leases.
- The combined workload returns `[tx,el]` with a live transaction and a CSS child. Main, teardown, B and C let the same caller inspect both, then release both at raw close. A's single SQL domain refused the second provider before browser entry and retired the SQL state. **A second A control with a fixed SQL and browser pair succeeded** with the identical FQL and caller. It requires advance knowledge of both providers, SQL opening first, explicit disposal order and one execution-to-result transfer. This disproves an argument for a general ledger based solely on the single-slot failure. The fixed pair lacks generic composition, a common cross-provider limit and independent fault isolation inside its close. It moves accounting into providers. Supporting arbitrary independently registered producers remains a separate decision.
- [HTTP](testdata/providers/http_test.go) invokes the real fixed-arity standard function on a local server through a [counted transport](testdata/providers/body_test.go). With limit four the next FQL callback observed exactly one body close. All four bytes survived raw close. With limit three the typed size error prevented that callback and the body still closed once.

The browser was Brave reporting Chrome/159.0.8154.59, using a disposable profile and a private loopback endpoint per test. Target observations count page targets with fixture URLs. They leave remote object IDs, sockets and heap unmeasured. The stream control establishes successful subscription and close only. The combined A control tests a fixed pair on successful disposal. Appending additional domains, concurrent provider shutdown, cleanup panics inside that pair, remote reference bounds and real independent leases on a shared page remain unqualified.

## Reproduction and evidence

Use Go 1.27.4 with race support, the generated main, feature and candidate trees, and a local contrib Git repository containing the pinned object. From this bundle set `trees` and `contrib` to their respective absolute paths. Use an absolute path to a Chromium-family executable. Without it the browser tests skip. The local server and headless browser need permission to listen on loopback.

```sh
out=$(mktemp -d)
export XA1_BROWSER='/Applications/Brave Browser.app/Contents/MacOS/Brave Browser'
GOWORK=off go run testdata/providers/replay.go "$trees" "$contrib" "$out/providers"
```

The [driver](testdata/providers/replay.go) exports just the pinned contrib modules. It runs seven [SQLite](evidence/providers/control-sqlite.txt) and eleven [HTML](evidence/providers/control-html.txt) control tests against their declared dependencies. In scratch it selects each VM via local module replacements, leaving production dependencies unchanged. The unmodified [registrations fail to compile](evidence/providers/unadapted.txt) against teardown. Their alpha.64 callbacks take `context.Context` where Ferret expects `runtime.CallContext`.

The [stock](testdata/providers/stock.txt) and [candidate](testdata/providers/candidate.txt) adapters pass common [factory bodies](testdata/providers/fql_test.go) through the selected dispatch. They exercise the actual SQLite core with modernc.org/sqlite v1.61.1 and the actual CDP driver. The HTML adapter fixes the driver and URL to this fixture. This qualifies a provider slice and gives no assurance of drop-in compatibility with the full downstream modules.

| VM | Local run | Two race detector repetitions |
| --- | --- | --- |
| Main | [normal](evidence/providers/main.txt) | [race](evidence/providers/main-race.txt) |
| Published teardown | [normal](evidence/providers/feature.txt) | [race](evidence/providers/feature-race.txt) |
| A | [normal](evidence/providers/A.txt) | [race](evidence/providers/A-race.txt) |
| B | [normal](evidence/providers/B.txt) | [race](evidence/providers/B-race.txt) |
| C | [normal](evidence/providers/C.txt) | [race](evidence/providers/C-race.txt) |

The [final repeat](evidence/providers-final/) on the corrected overlays passed the same 25 top-level provider cases and 50 race repetitions, plus the 18 downstream controls and the direct browser control. Both runs retain the unadapted compilation failure. No browser checks were skipped.

These are behavioral runs. The times in Go test logs include browser startup and are unsuitable for estimating ownership overhead.
