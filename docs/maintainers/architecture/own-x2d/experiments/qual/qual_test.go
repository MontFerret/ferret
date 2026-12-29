//go:build ownx2d_managed

// Package qual runs the OWN.X2d qualification scenarios as FQL on the real VM
// of a managed experimental build, at every optimizer level. Assertions are on
// physical state and on the order of release events, not on totals alone.
package qual

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	ferretjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/own"
	"github.com/MontFerret/ferret/v2/pkg/rnd"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/fixture"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/harness"
)

type scenario struct {
	name  string
	query string

	// root is the expected String of the result root; empty skips the check.
	root string
	// fails expects Run to fail; wantErr, when set, must be in the chain.
	fails   bool
	wantErr error

	// opens is the expected number of physical opens. liveAtReturn is how
	// many are still open when Run returns, that is, held by the result.
	opens        int
	liveAtReturn int

	// order lists event pairs: each first must precede its second.
	order [][2]string
	// absentAtReturn are events that must not have happened when Run returns.
	absentAtReturn []string
	// setup may install hooks.
	setup func(t *testing.T, w *fixture.World)
}

func eachLevel(t *testing.T, fn func(t *testing.T, level compiler.OptimizationLevel)) {
	t.Helper()

	for _, l := range harness.Levels {
		t.Run(l.Name, func(t *testing.T) { fn(t, l.Level) })
	}
}

func compile(t *testing.T, level compiler.OptimizationLevel, w *fixture.World, query string) *harness.Machine {
	t.Helper()

	m, err := harness.CompileAt(level, query, nil, w.Register)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}

	return m
}

func setLimit(t *testing.T, limit int) {
	t.Helper()

	own.DefaultLimit = limit

	t.Cleanup(func() { own.DefaultLimit = 0 })
}

func rootJSON(t *testing.T, res *vm.Result) string {
	t.Helper()

	var out bytes.Buffer

	if err := ferretjson.Default.Encode(context.Background(), &out, res.Root()); err != nil {
		t.Fatalf("encode root: %v", err)
	}

	return strings.TrimSpace(out.String())
}

func checkScenario(t *testing.T, level compiler.OptimizationLevel, sc scenario) {
	t.Helper()

	w := fixture.NewWorld()

	if sc.setup != nil {
		sc.setup(t, w)
	}

	checkScenarioIn(t, level, w, sc)
}

func checkScenarioIn(t *testing.T, level compiler.OptimizationLevel, w *fixture.World, sc scenario) {
	t.Helper()

	m := compile(t, level, w, sc.query)

	// The caller's context carries a value, as the engine's does: the random
	// source that RANDOM::SHUFFLE reads through the execution context.
	res, err := m.Run(rnd.WithContext(context.Background(), rnd.NewSeed(1)))

	switch {
	case sc.fails && err == nil:
		t.Fatalf("run succeeded, want failure")
	case !sc.fails && err != nil:
		t.Fatalf("run failed: %v", err)
	case sc.wantErr != nil && !errors.Is(err, sc.wantErr):
		t.Fatalf("got %v, want %v", err, sc.wantErr)
	}

	events := w.Events()

	if w.Opens() != sc.opens {
		t.Errorf("opens %d, want %d: %v", w.Opens(), sc.opens, events)
	}

	if w.Active() != sc.liveAtReturn {
		t.Errorf("open at return %d, want %d: %v", w.Active(), sc.liveAtReturn, events)
	}

	for _, pair := range sc.order {
		if !w.Before(pair[0], pair[1]) {
			t.Errorf("want %q before %q: %v", pair[0], pair[1], events)
		}
	}

	for _, e := range sc.absentAtReturn {
		if slices.Contains(events, e) {
			t.Errorf("%q happened before Run returned: %v", e, events)
		}
	}

	if err == nil {
		if sc.root != "" {
			if got := rootJSON(t, res); got != sc.root {
				t.Errorf("root %s, want %s", got, sc.root)
			}
		}

		if cerr := res.Close(); cerr != nil {
			t.Errorf("close: %v", cerr)
		}

		if cerr := res.Close(); cerr != nil {
			t.Errorf("repeated close: %v", cerr)
		}
	}

	if w.Active() != 0 {
		t.Errorf("still open after disposal: %d: %v", w.Active(), w.Events())
	}

	if d := w.Doubles(); len(d) != 0 {
		t.Errorf("duplicate release attempts: %v: %v", d, w.Events())
	}

	if w.App.Attempts() != 0 {
		t.Errorf("borrowed application resource was released %d times", w.App.Attempts())
	}
}

func runScenarios(t *testing.T, scenarios []scenario) {
	t.Helper()

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			eachLevel(t, func(t *testing.T, level compiler.OptimizationLevel) {
				checkScenario(t, level, sc)
			})
		})
	}
}

// Traversal-local resources: a cursor acquired through the context Iterate
// received is private to the traversal and ends with it, on every exit, before
// subsequent work. Borrowed sources are never released.
func TestTraversalPrivateLifetime(t *testing.T) {
	released := "release:cursor"

	runScenarios(t, []scenario{
		{name: "exhaustion", query: `RETURN FOR x IN TABLE(3) RETURN x`, root: "[1,2,3]", opens: 1},
		{
			name:  "early exit",
			query: `LET a = (FOR x IN TABLE(5) LIMIT 2 RETURN x) LET p = PROBE("after") RETURN a`,
			root:  "[1,2]", opens: 1,
			order: [][2]string{{released, "probe:after"}},
		},
		{name: "read failure", query: `FOR x IN TABLE_FAIL(3, 2) RETURN x`, fails: true, wantErr: fixture.ErrBoom, opens: 1},
		{name: "body failure", query: `FOR x IN TABLE(3) RETURN FAIL()`, fails: true, wantErr: fixture.ErrBoom, opens: 1},
		{name: "body panic", query: `FOR x IN TABLE(3) RETURN PANIC()`, fails: true, opens: 1},
		{
			name:  "settles before subsequent work",
			query: `LET a = (FOR x IN TABLE(2) RETURN x) LET p = PROBE("after") RETURN a`,
			root:  "[1,2]", opens: 1,
			order: [][2]string{{released, "probe:after"}},
		},
		{
			name:  "nested",
			query: `LET r = (FOR a IN TABLE_NAMED("outer", 2) FOR b IN TABLE_NAMED("inner", 2) RETURN b) LET p = PROBE("after") RETURN r`,
			root:  "[1,2,1,2]", opens: 3,
			order: [][2]string{{"release:inner", "probe:after"}, {"release:outer", "probe:after"}},
		},
		{
			name:  "nested releases inner before the outer continues",
			query: `FOR a IN TABLE_NAMED("outer", 2) LET inner = (FOR b IN TABLE_NAMED("inner", 1) RETURN b) RETURN PROBE("body")`,
			opens: 3,
			order: [][2]string{{"release:inner", "probe:body"}, {"probe:body", "release:outer"}},
		},
		{
			name:  "lazy cursor opened after Iterate returned",
			query: `LET a = (FOR x IN TABLE_LAZY(2) RETURN x) LET p = PROBE("after") RETURN a`,
			root:  "[1,2]", opens: 1,
			order: [][2]string{{"open:cursor", released}, {released, "probe:after"}},
		},
		{
			name:  "independently acquired rows outlive their cursor",
			query: `LET rows = (FOR r IN TABLE_ROWS(2) RETURN r) LET p = PROBE("after") RETURN [USE(rows[0]), USE(rows[1])]`,
			root:  `["row1","row2"]`, opens: 3, liveAtReturn: 2,
			order:          [][2]string{{released, "probe:after"}},
			absentAtReturn: []string{"release:row1", "release:row2"},
		},
		{name: "borrowed source", query: `RETURN FOR x IN LENT(3) RETURN x`, root: "[1,2,3]"},
		{
			name:  "COUNT falls back to a scoped traversal",
			query: `LET n = COUNT(TABLE(3)) LET p = PROBE("after") RETURN n`,
			root:  "3", opens: 1,
			order: [][2]string{{released, "probe:after"}},
		},
		{
			name:  "collection conversion",
			query: `LET a = TO_ARRAY(TABLE(3)) LET p = PROBE("after") RETURN a`,
			root:  "[1,2,3]", opens: 1,
			order: [][2]string{{released, "probe:after"}},
		},
		{
			name:  "SDK decode traversal",
			query: `LET n = DECODE_INTS(TABLE(3)) LET p = PROBE("after") RETURN n`,
			root:  "3", opens: 1,
			order: [][2]string{{released, "probe:after"}},
		},
		{
			name:  "LENGTH with provider-local temporary work",
			query: `LET n = LENGTH(PROVIDER()) LET p = PROBE("after") RETURN n`,
			root:  "7", opens: 1,
			order: [][2]string{{"release:count-cursor", "probe:after"}},
		},
	})
}

// A caught failure leaves the traversals it exited behind. Their private
// guards settle before the program continues, while enclosing traversals stay
// open.
func TestCaughtTraversalFailureSettlesExitedGuards(t *testing.T) {
	runScenarios(t, []scenario{
		{
			name:  "inline protected subquery",
			query: `LET a = (FOR x IN TABLE(3) RETURN FAIL())? LET p = PROBE("after") RETURN p`,
			root:  `"after"`, opens: 1,
			order: [][2]string{{"release:cursor", "probe:after"}},
		},
		{
			name: "protected call across frames",
			query: `FUNC scan() => (FOR x IN TABLE(3) RETURN FAIL())
LET a = scan()?
LET p = PROBE("after")
RETURN p`,
			root: `"after"`, opens: 1,
			order: [][2]string{{"release:cursor", "probe:after"}},
		},
		{
			name: "nested traversals across frames",
			query: `FUNC scan() => (FOR a IN TABLE_NAMED("outer", 2) FOR b IN TABLE_NAMED("inner", 2) RETURN FAIL())
LET a = scan()?
LET p = PROBE("after")
RETURN p`,
			root: `"after"`, opens: 2,
			order: [][2]string{{"release:inner", "release:outer"}, {"release:outer", "probe:after"}},
		},
		{
			name:  "enclosing traversal survives the caught inner failure",
			query: `FOR a IN TABLE_NAMED("outer", 2) LET r = (FOR b IN TABLE_NAMED("inner", 2) RETURN FAIL())? RETURN PROBE("body")`,
			opens: 3,
			order: [][2]string{{"release:inner", "probe:body"}, {"probe:body", "release:outer"}},
		},
		{
			name:  "private work of a caught native failure",
			query: `LET a = OPEN_PRIVATE_THEN_FAIL("tmp")? LET p = PROBE("after") RETURN p`,
			root:  `"after"`, opens: 1,
			order: [][2]string{{"release:tmp", "probe:after"}},
		},
	})
}

// Duplicate cleanup (review finding F4): the release action that a producer
// registered is the only release authority. A consumer never closes a value
// because it happens to implement io.Closer.
func TestSingleReleaseAuthority(t *testing.T) {
	runScenarios(t, []scenario{
		{name: "borrowed closable self-iterator in FOR", query: `RETURN FOR x IN SELF() RETURN x`, root: "[1,2,3]"},
		{name: "borrowed closable self-iterator in COUNT", query: `RETURN COUNT(SELF())`, root: "3"},
		{name: "borrowed closable self-iterator in TO_ARRAY", query: `RETURN TO_ARRAY(SELF())`, root: "[1,2,3]"},
		{name: "borrowed closable self-iterator in SDK decode", query: `RETURN DECODE_INTS(SELF())`, root: "3"},
		{name: "borrowed closable self-iterator as result", query: `RETURN SELF()`},
		{name: "fresh closer-shaped cursor in FOR", query: `RETURN FOR x IN TABLE_CLOSER(3) RETURN x`, root: "[1,2,3]", opens: 1},
		{name: "fresh closer-shaped cursor in COUNT", query: `RETURN COUNT(TABLE_CLOSER(3))`, root: "3", opens: 1},
		{name: "fresh closer-shaped cursor in TO_ARRAY", query: `RETURN TO_ARRAY(TABLE_CLOSER(3))`, root: "[1,2,3]", opens: 1},
		{name: "fresh closer-shaped cursor in SDK decode", query: `RETURN DECODE_INTS(TABLE_CLOSER(3))`, root: "3", opens: 1},
		{name: "fresh closer-shaped cursor, early exit", query: `RETURN FOR x IN TABLE_CLOSER(5) LIMIT 1 RETURN x`, root: "[1]", opens: 1},
		{name: "registered resource", query: `RETURN OPEN("a")`, opens: 1, liveAtReturn: 1},
		{name: "wrapper aliases", query: `LET c = OPEN("a") LET d = c RETURN [c, d, [c]]`, opens: 1, liveAtReturn: 1},
		{name: "independent checkouts of one backend", query: `LET p = PROVIDER() RETURN [p.connection, p.connection, p[1]]`, opens: 3, liveAtReturn: 3},
		{name: "borrowed application resource", query: `LET p = PROVIDER() RETURN [APP(), p.app, p[0]]`},
		{
			name:  "closer-shaped destination that failed",
			query: `LET r = REVERSE(EXT_LIST_CLOSER_FAIL(3, 2))? RETURN PROBE("after")`,
			opens: 1,
			order: [][2]string{{"release:destination", "probe:after"}},
		},
		{name: "closer-shaped destination that succeeded", query: `RETURN REVERSE(EXT_LIST_CLOSER(3))[0]`, root: "3", opens: 1, liveAtReturn: 1},
	})
}

// Publication: an independently acquired resource is published to the
// execution, survives later errors and panics of the operation that acquired
// it, moves to the result on success and ends at the failed terminal otherwise.
func TestPublication(t *testing.T) {
	runScenarios(t, []scenario{
		{name: "returned", query: `RETURN USE(OPEN("a"))`, root: `"a"`, opens: 1, liveAtReturn: 1, absentAtReturn: []string{"release:a"}},
		{name: "not in the result graph", query: `LET c = OPEN("a") RETURN 1`, root: "1", opens: 1, liveAtReturn: 1},
		{name: "capability getter", query: `RETURN USE(PROVIDER().connection)`, root: `"checkout"`, opens: 1, liveAtReturn: 1},
		{name: "failed execution", query: `LET c = OPEN("a") RETURN FAIL()`, fails: true, wantErr: fixture.ErrBoom, opens: 1},
		{name: "panicking execution", query: `LET c = OPEN("a") RETURN PANIC()`, fails: true, opens: 1},
		{name: "published then setter failed", query: `RETURN XPUT(STORE_FAIL(), "k")`, fails: true, wantErr: fixture.ErrBoom, opens: 1},
		{
			name:  "survives a caught setter failure",
			query: `LET r = XPUT(STORE_FAIL(), "k")? LET p = PROBE("after") RETURN p`,
			root:  `"after"`, opens: 1, liveAtReturn: 1,
			absentAtReturn: []string{"release:backing-k"},
		},
		{
			name:  "survives a caught callback failure",
			query: `LET r = OPEN_THEN_FAIL("a")? LET p = PROBE("after") RETURN p`,
			root:  `"after"`, opens: 1, liveAtReturn: 1,
			absentAtReturn: []string{"release:a"},
		},
	})
}

// An independent lease is given back early by the program. The duty is
// settled once: repeating the release and disposing of the result are inert.
func TestIndependentLease(t *testing.T) {
	runScenarios(t, []scenario{
		{
			name:  "early release",
			query: `LET l = LEASE("a") LET u = UNLEASE(l) LET p = PROBE("after") RETURN [u, UNLEASE(l)]`,
			root:  "[true,true]", opens: 1,
			order: [][2]string{{"release:a", "probe:after"}},
		},
		{name: "kept until disposal", query: `RETURN LEASE("a")`, opens: 1, liveAtReturn: 1, absentAtReturn: []string{"release:a"}},
		{
			name:  "slot returns at early release",
			query: `LET a = LEASE("a") LET u = UNLEASE(a) RETURN LEASE("b")`,
			opens: 2, liveAtReturn: 1,
			order: [][2]string{{"release:a", "open:b"}},
			setup: func(t *testing.T, _ *fixture.World) { setLimit(t, 1) },
		},
	})
}

// External destinations (review finding F5): the backing that a factory
// creates for a compound operation is private until population succeeds, and a
// failed population releases it promptly, not at the terminal.
func TestExternalDestination(t *testing.T) {
	runScenarios(t, []scenario{
		{
			name:  "success publishes",
			query: `LET r = REVERSE(EXT_LIST(3)) LET p = PROBE("after") RETURN r[0]`,
			root:  "3", opens: 1, liveAtReturn: 1,
			order:          [][2]string{{"append:3", "probe:after"}},
			absentAtReturn: []string{"release:destination"},
		},
		{
			name:  "failed population rolls back promptly",
			query: `LET r = REVERSE(EXT_LIST_FAIL(3, 2))? LET p = PROBE("after") RETURN p`,
			root:  `"after"`, opens: 1,
			order: [][2]string{{"append:2", "release:destination"}, {"release:destination", "probe:after"}},
		},
		{
			name:  "failed population, uncaught",
			query: `RETURN REVERSE(EXT_LIST_FAIL(3, 1))`, fails: true, wantErr: fixture.ErrBoom, opens: 1,
			order: [][2]string{{"append:1", "release:destination"}},
		},
		{
			name:  "panicking population",
			query: `RETURN REVERSE(EXT_LIST_PANIC(3, 2))`, fails: true, opens: 1,
			order: [][2]string{{"append:2", "release:destination"}},
		},
		{name: "native destination needs no scope", query: `RETURN REVERSE([1, 2, 3])`, root: "[3,2,1]"},
		{
			name:  "SHUFFLE success publishes",
			query: `LET r = RANDOM::SHUFFLE(EXT_LIST(3)) LET p = PROBE("after") RETURN LENGTH(r)`,
			root:  "3", opens: 1, liveAtReturn: 1,
			order:          [][2]string{{"append:3", "probe:after"}},
			absentAtReturn: []string{"release:destination"},
		},
		{
			name:  "SHUFFLE failed population rolls back promptly",
			query: `LET r = RANDOM::SHUFFLE(EXT_LIST_FAIL(3, 2))? LET p = PROBE("after") RETURN p`,
			root:  `"after"`, opens: 1,
			order: [][2]string{{"append:2", "release:destination"}, {"release:destination", "probe:after"}},
		},
		{
			name:  "MERGE success publishes",
			query: `LET r = MERGE(EXT_MAP(3)) LET p = PROBE("after") RETURN r.k2`,
			root:  "2", opens: 1, liveAtReturn: 1,
			order:          [][2]string{{"set:3", "probe:after"}},
			absentAtReturn: []string{"release:destination"},
		},
		{
			name:  "MERGE failed population rolls back promptly",
			query: `LET r = MERGE(EXT_MAP_FAIL(3, 2))? LET p = PROBE("after") RETURN p`,
			root:  `"after"`, opens: 1,
			order: [][2]string{{"set:2", "release:destination"}, {"release:destination", "probe:after"}},
		},
	})
}

// A cleanup failure during a caught unwind is not absorbed by the catch: the
// execution fails with the original and the cleanup error. This is the
// prototype's provisional policy.
func TestCleanupFailureDuringCaughtUnwindFailsTheRun(t *testing.T) {
	eachLevel(t, func(t *testing.T, level compiler.OptimizationLevel) {
		w := fixture.NewWorld()
		m := compile(t, level, w, `LET a = (FOR x IN TABLE_BAD_RELEASE(3) RETURN FAIL())? LET p = PROBE("after") RETURN p`)

		_, err := m.Run(context.Background())
		if !errors.Is(err, fixture.ErrBoom) || !errors.Is(err, fixture.ErrCleanup) {
			t.Fatalf("got %v, want the original and the cleanup error", err)
		}

		if w.Opens() != 1 || w.Active() != 0 || len(w.Doubles()) != 0 {
			t.Fatalf("physical state: %v", w.Events())
		}

		if slices.Contains(w.Events(), "probe:after") {
			t.Fatalf("the program continued past a failed cleanup: %v", w.Events())
		}
	})
}

// A result cannot be closed during a conversion. The refused close leaves the
// result open, so that it can be closed once the conversion has ended.
func TestResultCloseDuringConversionCanBeRepeated(t *testing.T) {
	w := fixture.NewWorld()
	m := compile(t, compiler.Full, w, `RETURN OPEN("held")`)

	res, err := m.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	cctx, end, err := res.ConversionContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := sdk.Acquire(cctx, w.Open("encoded")); err != nil {
		t.Fatal(err)
	}

	if err := res.Close(); !errors.Is(err, own.ErrBusy) {
		t.Fatalf("close during a conversion: %v, want ErrBusy", err)
	}

	if w.Active() != 2 {
		t.Fatalf("a refused close released something: %v", w.Events())
	}

	if err := end(); err != nil {
		t.Fatal(err)
	}

	// The conversion's publication and the execution's are still held.
	if w.Active() != 2 {
		t.Fatalf("ending the conversion released publications: %v", w.Events())
	}

	if err := res.Close(); err != nil {
		t.Fatal(err)
	}

	if w.Active() != 0 || len(w.Doubles()) != 0 {
		t.Fatalf("after the repeated close: %v", w.Events())
	}
}

// Concurrent unrelated acquisition during traversal initialization can be
// neither captured nor released by that traversal.
func TestConcurrentUnrelatedAcquisitionDuringIterate(t *testing.T) {
	eachLevel(t, func(t *testing.T, level compiler.OptimizationLevel) {
		w := fixture.NewWorld()
		inIterate, acquired := make(chan struct{}), make(chan error, 1)

		w.SetHook("spawn", func(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
			// A worker of this execution, holding the execution context.
			go func() {
				<-inIterate

				_, err := sdk.Acquire(ctx, w.Open("other"))
				acquired <- err
			}()

			return arg, nil
		})

		w.SetHook("table", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &fixture.Table{W: w, Rows: 2, OnIterate: func(context.Context) {
				// The cursor is already acquired. Let the unrelated
				// acquisition land strictly inside Iterate.
				close(inIterate)

				if err := <-acquired; err != nil {
					t.Errorf("unrelated acquisition: %v", err)
				}
			}}, nil
		})

		checkScenarioIn(t, level, w, scenario{
			query: `LET s = HOOK("spawn", 0) LET a = (FOR x IN HOOK("table", 2) RETURN x) LET p = PROBE("after") RETURN a`,
			root:  "[1,2]", opens: 2, liveAtReturn: 1,
			order:          [][2]string{{"open:cursor", "open:other"}, {"release:cursor", "probe:after"}},
			absentAtReturn: []string{"release:other"},
		})
	})
}

// A full account refuses before the factory, including through a nested
// indirect acquisition and through a provider-local scope.
func TestAdmissionLimit(t *testing.T) {
	setLimit(t, 1)

	for _, query := range []string{
		`RETURN [OPEN("a"), OPEN("b")]`,
		`RETURN [OPEN("a"), PROVIDER().connection]`,
		`RETURN [OPEN("a"), LENGTH(PROVIDER())]`,
		`RETURN [OPEN("a"), COUNT(TABLE(2))]`,
		`RETURN [OPEN("a"), REVERSE(EXT_LIST(2))]`,
	} {
		t.Run(query, func(t *testing.T) {
			eachLevel(t, func(t *testing.T, level compiler.OptimizationLevel) {
				w := fixture.NewWorld()
				m := compile(t, level, w, query)

				_, err := m.Run(context.Background())
				if !errors.Is(err, sdk.ErrResourceLimit) {
					t.Fatalf("got %v, want the limit error", err)
				}

				if w.Starts() != 1 {
					t.Fatalf("factories entered: %d, want 1: %v", w.Starts(), w.Events())
				}

				if w.Active() != 0 || len(w.Doubles()) != 0 {
					t.Fatalf("after failed run: %v", w.Events())
				}
			})
		})
	}
}

// A context retained by one execution cannot acquire against the next
// execution of the same VM, and leaves that execution's account untouched.
func TestStaleContextAfterVMReuse(t *testing.T) {
	eachLevel(t, func(t *testing.T, level compiler.OptimizationLevel) {
		w := fixture.NewWorld()
		calls := 0

		var staleErr error

		w.SetHook("step", func(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
			calls++

			if calls == 1 {
				w.Retain(context.WithValue(ctx, "derived", true))

				return arg, nil
			}

			_, staleErr = sdk.Acquire(w.Retained(0), w.Open("stale"))

			h, err := sdk.Acquire(ctx, w.Open("fresh"))
			if err != nil {
				return runtime.None, err
			}

			return &fixture.Conn{H: h}, nil
		})

		m := compile(t, level, w, `RETURN HOOK("step", 1)`)

		first, err := m.Run(context.Background())
		if err != nil {
			t.Fatal(err)
		}

		second, err := m.Run(context.Background())
		if err != nil {
			t.Fatal(err)
		}

		if !errors.Is(staleErr, sdk.ErrExpired) {
			t.Fatalf("stale context: got %v, want ErrExpired", staleErr)
		}

		if w.Starts() != 1 {
			t.Fatalf("a stale authority reached a factory: %v", w.Events())
		}

		if st := second.OwnStats(); st.Accepted != 1 || st.Charged != 1 {
			t.Fatalf("second execution's account: %+v", st)
		}

		if st := first.OwnStats(); st != (own.Stats{}) {
			t.Fatalf("first result gained custody: %+v", st)
		}

		_ = first.Close()

		if w.Active() != 1 {
			t.Fatal("closing the first result must not touch the second")
		}

		_ = second.Close()

		if w.Active() != 0 || len(w.Doubles()) != 0 {
			t.Fatalf("after disposal: %v", w.Events())
		}
	})
}

// Result-scoped acquisition (review finding F6): the result keeps the policy
// of the execution that produced it, even when that execution acquired
// nothing, the default has changed since, and the VM has been reused.
func TestResultConversionKeepsOriginalPolicy(t *testing.T) {
	w := fixture.NewWorld()
	m := compile(t, compiler.Full, w, `RETURN 1`)

	own.DefaultLimit = 1

	t.Cleanup(func() { own.DefaultLimit = 0 })

	res, err := m.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	own.DefaultLimit = 0 // the mutable default moves on

	other, err := m.Run(context.Background()) // and so does the VM
	if err != nil {
		t.Fatal(err)
	}

	defer other.Close()

	cctx, end, err := res.ConversionContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := sdk.Acquire(cctx, w.Open("encoded-1")); err != nil {
		t.Fatalf("first result-scoped acquisition: %v", err)
	}

	if _, err := sdk.Acquire(cctx, w.Open("encoded-2")); !errors.Is(err, sdk.ErrResourceLimit) {
		t.Fatalf("conversion must admit against the original limit of 1: %v", err)
	}

	if w.Starts() != 1 {
		t.Fatalf("factory ran past the inherited limit: %v", w.Events())
	}

	if _, _, err := res.ConversionContext(context.Background()); err == nil {
		t.Fatal("conversion must be one-shot")
	}

	if err := end(); err != nil {
		t.Fatal(err)
	}

	if _, err := sdk.Acquire(cctx, w.Open("late")); !errors.Is(err, sdk.ErrExpired) {
		t.Fatalf("conversion authority after its end: %v", err)
	}

	if w.Active() != 1 {
		t.Fatal("the duty accepted during conversion stays with the result")
	}

	if st := other.OwnStats(); st != (own.Stats{}) {
		t.Fatalf("the reused VM's result was charged: %+v", st)
	}

	if err := res.Close(); err != nil {
		t.Fatal(err)
	}

	if w.Active() != 0 || w.Released("encoded-1") != 1 {
		t.Fatalf("after disposal: %v", w.Events())
	}
}

// A factory still in flight when the program ends is waited for; its product
// is rolled back and never published.
func TestBlockedFactoryAtVMTerminal(t *testing.T) {
	w := fixture.NewWorld()
	inFactory, gate := make(chan struct{}), make(chan struct{})
	late := make(chan error, 1)

	w.SetHook("worker", func(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
		go func() {
			_, err := sdk.Acquire(ctx, func(c context.Context) (*fixture.Handle, func() error, error) {
				close(inFactory)
				<-gate

				return w.Open("late")(c)
			})
			late <- err
		}()

		<-inFactory

		return arg, nil
	})

	m := compile(t, compiler.Full, w, `LET c = OPEN("parent") RETURN HOOK("worker", 1)`)
	done := make(chan *vm.Result, 1)

	go func() {
		res, err := m.Run(context.Background())
		if err != nil {
			t.Errorf("run: %v", err)
		}

		done <- res
	}()

	<-inFactory
	time.Sleep(20 * time.Millisecond)

	select {
	case <-done:
		t.Fatal("Run returned while an admitted factory was still in flight")
	default:
	}

	if w.Released("parent") != 0 {
		t.Fatal("parent released under an in-flight dependent")
	}

	close(gate)

	res := <-done

	if err := <-late; !errors.Is(err, sdk.ErrExpired) {
		t.Fatalf("late worker: got %v, want ErrExpired", err)
	}

	if w.Released("late") != 1 || w.Released("parent") != 0 {
		t.Fatalf("late product must be rolled back and the parent kept: %v", w.Events())
	}

	_ = res.Close()

	if w.Active() != 0 || len(w.Doubles()) != 0 {
		t.Fatalf("after disposal: %v", w.Events())
	}
}

// Without authority an acquiring helper refuses before opening. Standalone Go
// use is explicit.
func TestUnmanagedAndStandalone(t *testing.T) {
	w := fixture.NewWorld()
	p := &fixture.Provider{W: w}

	if _, err := p.Get(context.Background(), runtime.NewString("connection")); !errors.Is(err, sdk.ErrUnmanaged) {
		t.Fatalf("got %v, want ErrUnmanaged", err)
	}

	if _, err := (&fixture.Table{W: w, Rows: 1}).Iterate(context.Background()); !errors.Is(err, sdk.ErrUnmanaged) {
		t.Fatalf("got %v, want ErrUnmanaged", err)
	}

	if w.Starts() != 0 {
		t.Fatal("an unmanaged helper opened a resource")
	}

	// A loan needs no authority at all.
	if _, err := p.Get(context.Background(), runtime.NewString("app")); err != nil {
		t.Fatal(err)
	}

	ctx, dispose := sdk.Standalone(context.Background())

	v, err := p.Get(ctx, runtime.NewString("connection"))
	if err != nil || !strings.Contains(v.String(), "checkout") {
		t.Fatalf("standalone: %v %v", v, err)
	}

	n, err := runtime.ToList(ctx, &fixture.Table{W: w, Rows: 2})
	if err != nil || n.String() != "[1,2]" {
		t.Fatalf("standalone traversal: %v %v", n, err)
	}

	if w.Released("cursor") != 1 || w.Active() != 1 {
		t.Fatalf("traversal under a standalone owner: %v", w.Events())
	}

	if err := dispose(); err != nil {
		t.Fatal(err)
	}

	if w.Active() != 0 || len(w.Doubles()) != 0 {
		t.Fatalf("after disposal: %v", w.Events())
	}
}
