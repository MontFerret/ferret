package matrix

import (
	"context"
	"errors"
	"strings"
	"time"

	ferret "github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/fake"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/harness"
)

// scenario is one cleanup situation. The query is the whole experiment: the
// verdict is derived from what the ledger observed, never from the runtime's
// own bookkeeping.
type scenario struct {
	// options adds engine options on the engine path.
	options func() []ferret.Option

	// judge adds scenario-specific findings.
	judge func(f *findings, w *harness.World, out harness.Outcome)

	// custom replaces the default single-run execution.
	custom func(w *harness.World, path string) harness.Outcome

	id    string
	title string
	query string

	// want is the expected JSON output on the engine path. Empty means the
	// output is not part of the scenario.
	want string

	// path restricts the scenario to "engine" or "vm". Empty means both.
	path string

	timeout time.Duration

	// param passes a host-owned resource as @res.
	param bool

	// inspect makes the VM path use every resource in the live result.
	inspect bool

	// wantErr marks scenarios whose query is expected to fail.
	wantErr bool

	// closeFails marks scenarios where a Close error is the expected report,
	// not a query failure.
	closeFails bool

	// lateUse marks scenarios where a handle is deliberately used after it
	// was released; the resulting use-after-close is the expected outcome.
	lateUse bool

	// keeps names a resource that host code takes out of the run. It must
	// not be released by the runtime.
	keeps string

	// panics marks scenarios whose panic is expected to reach the caller.
	panics bool

	// steps, with abandon, is the number of steps taken after the first stop
	// before the debugging session is closed.
	steps int

	// abandon, on the debug path, closes the debugging session after steps
	// steps instead of running the query to its end.
	abandon bool
}

// scenarios are grouped by the situations the brief asks about. IDs are
// stable; results files refer to them.
var scenarios = []scenario{
	// --- R: multiple references to one resource -------------------------
	{id: "R1", title: "two variables", query: `LET a = OPEN("a") LET b = a RETURN [USE(a), USE(b)]`, want: `["a","a"]`},
	{id: "R2", title: "alias returned by a host function", query: `LET a = OPEN("a") LET b = IDENT(a) RETURN [USE(a), USE(b)]`, want: `["a","a"]`},
	{id: "R3", title: "same resource in two containers", query: `LET a = OPEN("a") LET x = [a, a] LET y = { p: a, q: a } RETURN LENGTH(x)`, want: `2`},
	{id: "R4", title: "captured by a nested function", query: `LET a = OPEN("a") FUNC f() => USE(a) RETURN f()`, want: `"a"`},
	{id: "R5", title: "through a UDF parameter and return", query: `FUNC id(x) => x LET a = OPEN("a") LET b = id(a) RETURN USE(b)`, want: `"a"`},

	// --- N: nested inside arrays and objects ----------------------------
	{id: "N1", title: "array literal, not returned", query: `LET a = OPEN("a") LET xs = [a] RETURN 1`, want: `1`},
	{id: "N2", title: "object literal, not returned", query: `LET a = OPEN("a") LET o = { conn: a } RETURN 1`, want: `1`},
	{id: "N3", title: "deeply nested, not returned", query: `LET o = { a: [ { b: OPEN("a") } ] } RETURN 1`, want: `1`},
	{id: "N4", title: "loop projection kept in a variable", query: `LET xs = (FOR i IN 1..3 RETURN { c: OPEN(CONCAT("r", i)) }) RETURN LENGTH(xs)`, want: `3`},
	{id: "N5", title: "through SORT", query: `RETURN FOR i IN 1..3 LET r = OPEN(CONCAT("r", i)) SORT i DESC RETURN USE(r)`, want: `["r3","r2","r1"]`},
	{id: "N6", title: "through COLLECT INTO", query: `RETURN FOR i IN 1..3 LET r = OPEN(CONCAT("r", i)) COLLECT g = i % 2 INTO rs = r RETURN LENGTH(rs)`, want: `[1,2]`},

	// --- F: returned from native functions ------------------------------
	{id: "F1", title: "direct return value", query: `LET a = OPEN("a") RETURN USE(a)`, want: `"a"`},
	{id: "F2", title: "host array of resources", query: `LET xs = OPEN_MANY("m", 3) RETURN LENGTH(xs)`, want: `3`},
	{id: "F3", title: "host object holding a resource", query: `LET o = OPEN_OBJ("o") RETURN o.name`, want: `"o"`},
	{id: "F4", title: "opaque host wrapper", query: `LET w = OPEN_WRAPPED("w") RETURN USE(w)`, want: `"w"`},
	{id: "F5", title: "closer without a resource id", query: `LET a = OPEN_PLAIN("a") RETURN 1`, want: `1`},
	{id: "F6", title: "native returns a value and an error", query: `LET a = (OPEN_THEN_FAIL("a") ON ERROR RETURN NONE) RETURN 1`, want: `1`},

	// --- X: passed between execution contexts ---------------------------
	{id: "X1", title: "opened in a UDF frame, not returned", query: `FUNC f(n) { LET r = OPEN(n) RETURN USE(r) } RETURN [f("a"), f("b")]`, want: `["a","b"]`},
	{id: "X2", title: "returned from a UDF", query: `FUNC mk(n) => OPEN(n) LET a = mk("a") RETURN USE(a)`, want: `"a"`},
	{id: "X3", title: "argument of a tail-recursive UDF", query: `FUNC loop(r, n) => n == 0 ? USE(r) : loop(r, n - 1) RETURN loop(OPEN("a"), 5)`, want: `"a"`},
	{id: "X4", title: "used by a nested run", query: `LET a = OPEN("a") LET n = NEST("RETURN USE(@r)", a) RETURN USE(a)`, want: `"a"`},
	{id: "X5", title: "forwarded inside a nested run", query: `LET a = OPEN("a") LET n = NEST("LET x = IDENT(@r) RETURN USE(x)", a) RETURN USE(a)`, want: `"a"`},
	{id: "X6", title: "host-owned parameter, used", query: `RETURN USE(@res)`, want: `"host:res"`, param: true},
	{id: "X7", title: "host-owned parameter, forwarded by a host function", query: `LET r = IDENT(@res) RETURN USE(r)`, want: `"host:res"`, param: true},
	{id: "X8", title: "host-owned parameter, element of a stdlib result", query: `LET r = FIRST([@res]) RETURN USE(r)`, want: `"host:res"`, param: true},
	{id: "X9", title: "host-owned parameter in the result", query: `RETURN [@res]`, want: `["<res:host:res>"]`, param: true},

	{id: "X10", title: "moved out of the run to a host owner", query: `LET a = OPEN("a") LET k = KEEP(a) RETURN USE(a)`, want: `"a"`, keeps: "a", judge: judgeKept},

	// --- G: retained by native Go code ----------------------------------
	{id: "G1", title: "handle cached by a module", query: `LET a = OPEN("a") LET s = STASH(a) RETURN 1`, want: `1`, judge: judgeStash},
	{id: "G2", title: "goroutine uses the handle after the run", query: `LET a = OPEN("a") LET s = LATE_USE(a, 30) RETURN 1`, want: `1`, lateUse: true},
	{id: "G3", title: "goroutine acquires after the run", query: `LET s = LATE_OPEN("late", 30) RETURN 1`, want: `1`},

	// --- E: escaping through results ------------------------------------
	{id: "E1", title: "resource is the result", query: `RETURN OPEN("a")`, want: `"<res:a>"`, inspect: true},
	{id: "E2", title: "result array holds the resource", query: `RETURN [OPEN("a")]`, want: `["<res:a>"]`, inspect: true},
	{id: "E3", title: "result object literal holds the resource", query: `RETURN { conn: OPEN("a") }`, want: `{"conn":"<res:a>"}`, inspect: true},
	{id: "E4", title: "loop result of objects holding resources", query: `RETURN FOR i IN 1..3 RETURN { conn: OPEN(CONCAT("r", i)) }`, inspect: true},
	{id: "E5", title: "result value derived from a resource", query: `LET p = OPEN("p") RETURN CHILD(p, "c")`, want: `"<res:c>"`, inspect: true},
	{id: "E6", title: "loop result of derived values", query: `RETURN FOR i IN 1..2 LET p = OPEN(CONCAT("p", i)) RETURN CHILD(p, CONCAT("c", i))`, inspect: true},

	{id: "E7", title: "value acquires while it is materialized", query: `RETURN LAZY("z")`, want: `"z"`},
	{id: "E8", title: "lazy list yields new resources while it is encoded", query: `RETURN LAZY_LIST("e", 2)`, want: `["<res:e1>","<res:e2>"]`, path: "engine"},
	{id: "E9", title: "result is a cursor that the encoder reads", query: `RETURN CURSOR("cur", 3)`, want: `[1,2,3]`, path: "engine"},
	{id: "E10", title: "lazy list yields resources, then encoding fails", query: `RETURN [LAZY_LIST("e", 2), UNENCODABLE()]`, wantErr: true, path: "engine"},

	// --- H: mutable and opaque host containers --------------------------
	{id: "H1", title: "stored in an opaque host container", query: `LET b = BOX() LET n = BOX_PUT(b, OPEN("a")) RETURN n`, want: `1`},
	{id: "H2", title: "opaque host container is the result", query: `LET b = BOX() LET n = BOX_PUT(b, OPEN("a")) RETURN b`, want: `"<box>"`},
	{id: "H3", title: "read back from a host container", query: `LET b = BOX() LET n = BOX_PUT(b, OPEN("a")) LET r = BOX_LAST(b) RETURN USE(r)`, want: `"a"`},
	{id: "H4", title: "host-owned value read back from a host container", query: `LET b = BOX() LET n = BOX_PUT(b, @res) LET r = BOX_LAST(b) RETURN USE(r)`, want: `"host:res"`, param: true},

	// --- I: iteration and early termination -----------------------------
	{id: "I1", title: "cursor iterated to the end", query: `LET xs = (FOR v IN CURSOR("cur", 3) RETURN v) RETURN [xs, OPEN_COUNT()]`, want: `[[1,2,3],0]`},
	{id: "I2", title: "cursor cut short by LIMIT", query: `LET xs = (FOR v IN CURSOR("cur", 100) LIMIT 2 RETURN v) RETURN [xs, OPEN_COUNT()]`, want: `[[1,2],0]`},
	{id: "I3", title: "cursor fails mid-iteration", query: `RETURN FOR v IN CURSOR_FAIL("cur", 10, 3) RETURN v`, wantErr: true},
	{id: "I4", title: "cursor failure recovered by the query", query: `LET xs = ((FOR v IN CURSOR_FAIL("cur", 10, 3) RETURN v) ON ERROR RETURN []) RETURN [xs, OPEN_COUNT()]`, want: `[[],0]`},
	{id: "I5", title: "nested cursors", query: `RETURN FOR a IN CURSOR("o", 2) FOR b IN CURSOR("i", 2) RETURN OPEN_COUNT()`, want: `[2,2,2,2]`},
	{id: "I6", title: "loop body fails while a cursor is open", query: `RETURN FOR v IN CURSOR("cur", 5) LET x = (v == 2 ? BOOM() : v) RETURN x`, wantErr: true},
	{id: "I7", title: "event received", query: `LET e = EMITTER("e", 1) LET v = (WAITFOR EVENT "x" IN e) RETURN [v, OPEN_COUNT()]`, want: `[1,0]`},
	{id: "I8", title: "event wait times out", query: `LET v = (WAITFOR EVENT "x" IN EMITTER("e", 0) TIMEOUT 10ms ON TIMEOUT RETURN "t") RETURN [v, OPEN_COUNT()]`, want: `["t",0]`},
	{id: "I9", title: "event wait cancelled", query: `RETURN WAITFOR EVENT "x" IN EMITTER("e", 0)`, wantErr: true, timeout: 30 * time.Millisecond},
	{id: "I10", title: "resource released inside the loop body", query: `RETURN FOR i IN 1..5 LET r = OPEN(CONCAT("r", i)) LET u = USE(r) LET x = RELEASE(r) RETURN OPEN_COUNT()`, want: `[0,0,0,0,0]`},
	{id: "I11", title: "resource per iteration, never released", query: `RETURN FOR i IN 1..5 LET r = OPEN(CONCAT("r", i)) RETURN OPEN_COUNT()`, want: `[1,2,3,4,5]`},

	// --- P: errors, cancellation and panics -----------------------------
	{id: "P1", title: "error after acquisition", query: `LET a = OPEN("a") LET x = BOOM() RETURN 1`, wantErr: true},
	{id: "P2", title: "host function panics after acquisition", query: `LET a = OPEN("a") LET x = PANIC() RETURN 1`, wantErr: true},
	{id: "P3", title: "cancelled while blocked", query: `LET a = OPEN("a") LET s = SLEEP(5000) RETURN 1`, wantErr: true, timeout: 30 * time.Millisecond},
	{id: "P4", title: "error unwinds two UDF frames", query: `FUNC inner() { LET r = OPEN("b") RETURN BOOM() } FUNC outer() { LET r = OPEN("a") RETURN inner() } RETURN outer()`, wantErr: true},
	{id: "P5", title: "error in a UDF suppressed by the query", query: `FUNC f() { LET r = OPEN("a") LET b = BOOM() RETURN 1 } LET x = f()? RETURN [x, OPEN_COUNT()]`},
	{id: "P6", title: "acquisition retried three times", query: `LET xs = (FOR i IN 1..1 LET r = OPEN("a") LET b = BOOM() RETURN 1) ON ERROR RETRY 3 DELAY 0s OR RETURN [] RETURN [xs, OPEN_COUNT()]`},
	{id: "P7", title: "failing cursor retried twice", query: `LET xs = (FOR v IN CURSOR_FAIL("cur", 10, 3) RETURN v) ON ERROR RETRY 2 DELAY 0s OR RETURN [] RETURN [xs, OPEN_COUNT()]`},

	{id: "P8", title: "encoding fails after a successful run", query: `LET a = OPEN("a") RETURN [USE(a), UNENCODABLE()]`, wantErr: true, path: "engine"},
	{id: "P9", title: "after-run hook fails", query: `LET a = OPEN("a") RETURN USE(a)`, wantErr: true, path: "engine", options: failingAfterRunHook},
	{id: "P10", title: "before-run hook replaces the context", query: `LET a = OPEN("a") RETURN USE(a)`, want: `"a"`, path: "engine", options: contextReplacingHook},
	{id: "P11", title: "encoding panics after a successful run", query: `LET a = OPEN("a") RETURN [USE(a), PANIC_ON_ENCODE()]`, path: "engine", panics: true},

	// --- C: reentrant and concurrent use --------------------------------
	{id: "C1", title: "closed by the query through its own Close", query: `LET a = OPEN("a") LET x = CLOSE(a) RETURN OPEN_COUNT()`, want: `0`},
	{id: "C2", title: "released by the query through the registration", query: `LET a = OPEN("a") LET x = RELEASE(a) RETURN OPEN_COUNT()`, want: `0`},
	{id: "C3", title: "session reused for a second run", custom: runSessionTwice, path: "engine"},
	{id: "C4", title: "eight sessions of one plan in parallel", custom: runParallelSessions, path: "engine"},

	{id: "C5", title: "used by the query after it released it", query: `LET r = OPEN("r") LET x = RELEASE(r) RETURN USE(r)`, wantErr: true, lateUse: true},

	// --- L: cleanup failures --------------------------------------------
	{id: "L1", title: "Close fails after a successful run", query: `LET a = OPEN_FAILC("a") LET b = OPEN("b") RETURN 1`, closeFails: true, judge: judgeCloseErrorReported},
	{id: "L2", title: "Close fails after a failed run", query: `LET a = OPEN_FAILC("a") LET b = OPEN("b") LET x = BOOM() RETURN 1`, wantErr: true, closeFails: true, judge: judgeCloseErrorReported},
	{id: "L3", title: "Close panics", query: `LET a = OPEN("a") LET p = OPEN_PANICC("p") LET c = OPEN("c") RETURN 1`, closeFails: true, judge: judgeClosePanicContained},

	// --- V: providers with independent lifetimes ------------------------
	{id: "V1", title: "provider-owned handle, used", query: `LET s = SHARED() RETURN USE(s)`, want: `"host:shared"`},
	{id: "V2", title: "provider-owned handle in the result", query: `RETURN SHARED()`, want: `"<res:host:shared>"`},
	{id: "V3", title: "lease derived from a provider", query: `LET c = CHILD(SHARED(), "lease") RETURN USE(c)`, want: `"lease"`},

	// --- O: release order -----------------------------------------------
	{id: "O1", title: "derived resource and its parent", query: `LET p = OPEN("p") LET c = CHILD(p, "c") RETURN USE(c)`, want: `"c"`, judge: judgeChildFirst},
	{id: "O2", title: "three independent resources", query: `LET a = OPEN("a") LET b = OPEN("b") LET c = OPEN("c") RETURN 1`, want: `1`},
}

type hookKey struct{}

func failingAfterRunHook() []ferret.Option {
	return []ferret.Option{ferret.WithAfterRunHook(func(context.Context, error) error {
		return harness.ErrBoom
	})}
}

func contextReplacingHook() []ferret.Option {
	return []ferret.Option{ferret.WithBeforeRunHook(func(ctx context.Context) (context.Context, error) {
		return context.WithValue(ctx, hookKey{}, true), nil
	})}
}

func judgeKept(f *findings, w *harness.World, _ harness.Outcome) {
	if len(w.Retained) != 1 {
		f.problem("KEEP-MISSING")

		return
	}

	// The host owns the handle now and must still be able to use it.
	if _, err := harness.Use(w.Retained[0]); err != nil {
		f.problem("KEPT-HANDLE-DEAD")
	} else {
		f.note("kept handle usable after the run")
	}
}

func judgeStash(f *findings, w *harness.World, _ harness.Outcome) {
	if len(w.Retained) != 1 {
		f.problem("STASH-MISSING")

		return
	}

	// The module still holds the handle. Nothing can prevent that; what can be
	// observed is that the handle is dead rather than silently live.
	if _, err := harness.Use(w.Retained[0]); err == nil {
		f.note("retained handle still usable")
	} else {
		f.note("retained handle reports closed")
	}
}

func judgeCloseErrorReported(f *findings, _ *harness.World, out harness.Outcome) {
	switch {
	case errors.Is(out.Err, harness.ErrCloseFailed):
		f.note("close error reported with the run outcome")
	case errors.Is(out.CleanupErr, harness.ErrCloseFailed):
		f.note("close error reported by closing the result")
	default:
		f.problem("CLEANUP-ERROR-LOST")
	}
}

func judgeClosePanicContained(f *findings, _ *harness.World, out harness.Outcome) {
	switch {
	case out.Panic != "":
		// Reported by the generic check as PANIC-ESCAPED.
	case errors.Is(out.Err, fake.ErrClosePanic):
		f.note("close panic reported with the run outcome")
	case errors.Is(out.CleanupErr, fake.ErrClosePanic):
		f.note("close panic reported by closing the result")
	default:
		f.problem("CLEANUP-PANIC-LOST")
	}
}

func judgeChildFirst(f *findings, _ *harness.World, out harness.Outcome) {
	order := strings.Join(out.Final.CloseOrder, ",")
	if !strings.Contains(order, "c,p") {
		f.problem("PARENT-CLOSED-FIRST")
	}
}

var _ runtime.Value = runtime.None
