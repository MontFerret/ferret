//go:build ownx2c_patched

// Package tier2 runs FQL on the patched baseline export, where the VM begins
// the execution context itself and its consumers bracket traversals.
package tier2

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/engine"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/fixture"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/harness"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/sdkx"
)

func compile(t *testing.T, w *fixture.World, query string) *harness.Machine {
	t.Helper()

	m, err := harness.Compile(query, nil, w.Register)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}

	return m
}

func settle(t *testing.T, w *fixture.World, r *harness.Managed) {
	t.Helper()

	if err := r.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	if err := r.Close(); err != nil {
		t.Fatalf("repeated close: %v", err)
	}

	if w.Active() != 0 || w.Closes() != w.Opens() || w.App.Closed() != 0 {
		t.Fatalf("after disposal: active %d opens %d closes %d app closes %d", w.Active(), w.Opens(), w.Closes(), w.App.Closed())
	}
}

func limit(t *testing.T, n int) {
	t.Helper()
	sdkx.SetDefaultLimit(n)
	t.Cleanup(func() { sdkx.SetDefaultLimit(0) })
}

// FOR owns its traversal: a fresh cursor ends with the loop on every exit; a
// borrowed or published source is never closed by the loop.
func TestFORTraversal(t *testing.T) {
	cases := []struct {
		name       string
		query      string
		root       string
		wantErr    error
		anyErr     bool
		opens      int
		openAtExit int
		cursor     int
	}{
		{"exhaustion", `RETURN FLATTEN([(FOR x IN TABLE(3) RETURN x)])`, "[1,2,3]", nil, false, 1, 0, 1},
		{"statement loop", `FOR x IN TABLE(3) RETURN x`, "", nil, false, 1, 0, 1},
		{"early exit", `RETURN FLATTEN([(FOR x IN TABLE(5) LIMIT 2 RETURN x)])`, "[1,2]", nil, false, 1, 0, 1},
		{"read failure", `FOR x IN TABLE_FAIL(3, 2) RETURN x`, "", fixture.ErrBoom, false, 1, 0, 1},
		{"body failure", `FOR x IN TABLE(3) RETURN FAIL()`, "", fixture.ErrBoom, false, 1, 0, 1},
		{"body panic", `FOR x IN TABLE(3) RETURN PANIC()`, "", nil, true, 1, 0, 1},
		{"rows escape, cursor does not", `RETURN FLATTEN([(FOR r IN TABLE_ROWS(2) RETURN USE(r))])`, `["row1","row2"]`, nil, false, 3, 2, 1},
		{"borrowed", `RETURN FLATTEN([(FOR x IN LENT(3) RETURN x)])`, "[1,2,3]", nil, false, 0, 0, 0},
		{"producer settles at EOF", `FOR x IN TABLE_EOF(3) RETURN x`, "", nil, false, 1, 0, 1},
		{"nested", `RETURN FLATTEN([(FOR a IN TABLE(2) FOR b IN TABLE(2) RETURN b)])`, "[1,2,1,2]", nil, false, 3, 0, 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Two cursors at most are ever open together. A loop that kept
			// finished cursors until the terminal would be refused here.
			// Escaping rows are the execution's and count until disposal.
			limit(t, 2+tc.openAtExit)

			w := fixture.NewWorld()
			r := compile(t, w, tc.query).RunManaged(context.Background())

			switch {
			case tc.anyErr:
				if r.Err == nil {
					t.Fatal("no error")
				}
			case !errors.Is(r.Err, tc.wantErr) || (tc.wantErr == nil && r.Err != nil):
				t.Fatalf("err %v, want %v", r.Err, tc.wantErr)
			case tc.wantErr == nil && tc.root != "" && r.Root() != tc.root:
				t.Fatalf("root %s, want %s", r.Root(), tc.root)
			}

			if w.Opens() != tc.opens || w.Active() != tc.openAtExit {
				t.Fatalf("opens %d (want %d), open at return %d (want %d)", w.Opens(), tc.opens, w.Active(), tc.openAtExit)
			}

			settle(t, w, r)

			if got := w.ClosedCount("cursor"); got != tc.cursor {
				t.Fatalf("cursors closed %d times, want %d", got, tc.cursor)
			}
		})
	}

	t.Run("published source is lent to each loop", func(t *testing.T) {
		w := fixture.NewWorld()
		r := compile(t, w, `LET s = SELF(3) LET a = (FOR x IN s RETURN x) LET b = (FOR x IN s RETURN x) RETURN [LENGTH(a), LENGTH(b), USE(s)]`).RunManaged(context.Background())

		if r.Err != nil || r.Root() != `[3,3,"self"]` || w.Active() != 1 {
			t.Fatalf("%v %q active %d", r.Err, r.Root(), w.Active())
		}

		settle(t, w, r)

		if w.ClosedCount("self") != 1 {
			t.Fatal("published source closed by a loop or closed twice")
		}
	})

	t.Run("caught body failure", func(t *testing.T) {
		w := fixture.NewWorld()
		r := compile(t, w, `LET a = (FOR x IN TABLE(3) RETURN FAIL()) ON ERROR RETURN "caught" RETURN a`).RunManaged(context.Background())

		if r.Err != nil || r.Root() != "caught" {
			t.Fatalf("%v %q", r.Err, r.Root())
		}

		t.Logf("cursor open at return after a caught loop failure: %d", w.Active())
		settle(t, w, r)

		if w.ClosedCount("cursor") != 1 {
			t.Fatal("cursor not closed exactly once")
		}
	})

	t.Run("cancellation inside the loop", func(t *testing.T) {
		w := fixture.NewWorld()
		parent, cancel := context.WithCancel(context.Background())

		w.SetHook("cancel", func(_ context.Context, v runtime.Value) (runtime.Value, error) {
			cancel()

			return v, nil
		})

		r := compile(t, w, `FOR x IN TABLE(3) RETURN HOOK("cancel", x)`).RunManaged(parent)
		if !errors.Is(r.Err, context.Canceled) || w.Active() != 0 || w.ClosedCount("cursor") != 1 {
			t.Fatalf("err %v active %d", r.Err, w.Active())
		}

		settle(t, w, r)
	})
}

// The shared runtime helpers behind COUNT, TO_ARRAY and friends bracket their
// traversal too, with the released signatures.
func TestCompoundConsumers(t *testing.T) {
	cases := []struct {
		query      string
		root       string
		opens      int
		openAtExit int
	}{
		{`RETURN COUNT(TABLE(3))`, "3", 1, 0},
		{`RETURN TO_ARRAY(TABLE(3))`, "[1,2,3]", 1, 0},
		{`RETURN LENGTH(TO_ARRAY(TABLE_ROWS(3)))`, "3", 4, 3},
		{`RETURN COUNT(LENT(3))`, "3", 0, 0},
		{`RETURN LENGTH(PROVIDER())`, "3", 1, 0},
		{`RETURN [COUNT(TABLE(2)), COUNT(TABLE(2)), COUNT(TABLE(2))]`, "[2,2,2]", 3, 0},
	}

	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			// One traversal at a time, plus whatever escapes as rows.
			limit(t, 1+tc.openAtExit)

			w := fixture.NewWorld()
			r := compile(t, w, tc.query).RunManaged(context.Background())

			if r.Err != nil || r.Root() != tc.root {
				t.Fatalf("%v %q", r.Err, r.Root())
			}

			if w.Opens() != tc.opens || w.Active() != tc.openAtExit {
				t.Fatalf("opens %d (want %d), open at return %d (want %d)", w.Opens(), tc.opens, w.Active(), tc.openAtExit)
			}

			settle(t, w, r)
		})
	}
}

// Two raw results of one reused VM own their duties independently, and a
// conversion acquires against its own result after the VM moved on.
func TestRawResultsAndConversion(t *testing.T) {
	limit(t, 2)

	w := fixture.NewWorld()
	m := compile(t, w, `RETURN HOLD(OPEN("root"))`)
	first := m.RunManaged(context.Background())
	second := m.RunManaged(context.Background()) // VM reused, first still raw

	if first.Err != nil || second.Err != nil {
		t.Fatal(first.Err, second.Err)
	}

	// The first execution's context is dead: it cannot spend the second
	// execution's capacity or the first result's.
	if _, err := sdkx.Acquire(w.Retained(0), w.Open("stale")); !errors.Is(err, sdkx.ErrExpired) {
		t.Fatalf("stale execution context: %v", err)
	}

	cctx, end, err := first.Raw.ConversionContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := sdkx.Acquire(cctx, w.Open("codec")); err != nil {
		t.Fatalf("conversion acquisition: %v", err)
	}

	// The first result's account is now at its limit of two.
	if _, err := sdkx.Acquire(cctx, w.Open("over")); !errors.Is(err, sdkx.ErrLimit) {
		t.Fatalf("conversion over the result's limit: %v", err)
	}

	end()

	if _, err := sdkx.Acquire(cctx, w.Open("late")); !errors.Is(err, sdkx.ErrExpired) {
		t.Fatalf("conversion context after its end: %v", err)
	}

	if st := second.Raw.OwnStats(); st.Charged != 1 || st.Refused != 0 {
		t.Fatalf("the second result was touched: %+v", st)
	}

	if err := first.Close(); err != nil || w.ClosedCount("root") != 1 || w.ClosedCount("codec") != 1 {
		t.Fatalf("first close: %v", err)
	}

	if w.Active() != 1 {
		t.Fatalf("active %d, want the second result's root", w.Active())
	}

	settle(t, w, second)

	if w.Starts() != 3 {
		t.Fatalf("%d factories started, want 3", w.Starts())
	}
}

// The public engine path: an unchanged embedder, an unchanged native
// signature, and a module that acquires. The engine closes the raw result
// after encoding, so nothing stays open.
func TestEnginePublicPath(t *testing.T) {
	w := fixture.NewWorld()

	eng, err := engine.New(engine.WithFunctionsRegistrar(func(ns runtime.Namespace) {
		w.Register(ns.Function())
	}))
	if err != nil {
		t.Fatal(err)
	}

	out, err := eng.Run(context.Background(), source.NewAnonymous(`LET c = OPEN("conn") RETURN [USE(c), COUNT(TABLE(3)), USE(PROVIDER().connection)]`))
	if err != nil {
		t.Fatal(err)
	}

	content, err := out.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if got := string(content.Data); !strings.Contains(got, `["conn",3,"checkout"]`) {
		t.Fatalf("output %s", got)
	}

	if err := out.Close(); err != nil {
		t.Fatal(err)
	}

	if w.Opens() != 3 || w.Active() != 0 || w.Closes() != 3 {
		t.Fatalf("opens %d active %d closes %d", w.Opens(), w.Active(), w.Closes())
	}

	if err := eng.Close(); err != nil {
		t.Fatal(err)
	}
}
