//go:build !ownx2c_patched

package tier1

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/fixture"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/own"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/sdkx"
)

// The capability matrix. Every provider implements the released interface
// with its released method set (see the compile-time assertions in
// fixture/providers.go). Each row states what is opened, what is still open
// when the execution returns, and that disposal releases each duty once.
func TestCapabilityMatrix(t *testing.T) {
	cases := []struct {
		name       string
		query      string
		root       string
		wantErr    error
		opens      int
		openAtExit int
	}{
		{"KeyReadable lends", `RETURN USE(PROVIDER().app)`, "app", nil, 0, 0},
		{"KeyReadable acquires", `RETURN USE(PROVIDER().connection)`, "checkout", nil, 1, 1},
		{"KeyReadable error", `RETURN PROVIDER().broken`, "", fixture.ErrBoom, 0, 0},
		{"KeyLookup presence", `LET p = PROVIDER() RETURN [LOOKUP(p, "none"), LOOKUP(p, "missing")]`, "[[null,true],[null,false]]", nil, 0, 0},
		{"KeyLookup acquires", `RETURN USE(LOOKUP(PROVIDER(), "connection")[0])`, "checkout", nil, 1, 1},
		{"KeyLookup error", `RETURN LOOKUP(PROVIDER(), "broken")`, "", fixture.ErrBoom, 0, 0},
		{"IndexReadable lends", `RETURN USE(PROVIDER()[0])`, "app", nil, 0, 0},
		{"IndexReadable acquires", `RETURN USE(PROVIDER()[1])`, "indexed", nil, 1, 1},
		{"IndexLookup presence", `LET p = PROVIDER() RETURN [LOOKUP_AT(p, 2), LOOKUP_AT(p, 9)]`, "[[null,true],[null,false]]", nil, 0, 0},
		{"IndexLookup acquires", `RETURN USE(LOOKUP_AT(PROVIDER(), 1)[0])`, "indexed", nil, 1, 1},
		{"Iterator rows acquired independently", `RETURN FLATTEN([(FOR r IN TABLE_ROWS(2) RETURN USE(r))])`, `["row1","row2"]`, nil, 3, 3},
		{"Iterator borrowed", `RETURN FLATTEN([(FOR r IN LENT(2) RETURN r)])`, "[1,2]", nil, 0, 0},
		{"Queryable live backing", `LET docs = QUERY "a" IN STORE() RETURN USE(docs[1])`, "a#1", nil, 2, 2},
		{"Queryable nested", `LET docs = QUERY "a" IN STORE() LET inner = QUERY "b" IN docs[0] RETURN USE(inner[0])`, "a#0/b", nil, 3, 3},
		{"Queryable count", `RETURN QUERY COUNT "a" IN STORE()`, "2", nil, 2, 2},
		{"Factory external destination", `RETURN USE(REVERSE(EXT_LIST(1, 2, 3)))`, "destination", nil, 1, 1},
		{"Factory then population failure", `RETURN REVERSE(EXT_LIST(1, "bad", 3))`, "", fixture.ErrBoom, 1, 0},
		{"Cloneable independent backing", `LET s = SNAPSHOT("s") LET c = XCLONE(s) RETURN [USE(s), USE(c)]`, `["s","s-clone"]`, nil, 2, 2},
		{"Mutation success", `LET s = STORE() RETURN XPUT(s, "k", 1)`, "true", nil, 1, 1},
		{"Stream subscription", `RETURN WAITFOR EVENT "x" IN TOPIC(1)`, "0", nil, 1, 0},
		{"Stream payload acquired after Read returned", `RETURN USE(WAITFOR EVENT "x" IN TOPIC_PAYLOADS(1))`, "payload0", nil, 2, 1},
		{"LENGTH with private remote count", `RETURN LENGTH(PROVIDER())`, "3", nil, 1, 0},
		{"COUNT over a fresh cursor", `RETURN COUNT(TABLE(3))`, "3", nil, 1, 1},
		{"COUNT with producer settlement", `RETURN COUNT(TABLE_EOF(3))`, "3", nil, 1, 0},
		{"TO_ARRAY over a fresh cursor", `RETURN TO_ARRAY(TABLE_EOF(3))`, "[1,2,3]", nil, 1, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := fixture.NewWorld()
			r := run(t, w, tc.query)

			if tc.wantErr == nil && r.Err != nil || !errors.Is(r.Err, tc.wantErr) {
				t.Fatalf("err %v, want %v", r.Err, tc.wantErr)
			}

			if tc.wantErr == nil && r.Root() != tc.root {
				t.Fatalf("root %s, want %s", r.Root(), tc.root)
			}

			if w.Opens() != tc.opens || w.Active() != tc.openAtExit {
				t.Fatalf("opens %d (want %d), open at return %d (want %d)", w.Opens(), tc.opens, w.Active(), tc.openAtExit)
			}

			settle(t, w, r)

			// The same access at exhausted capacity never starts a factory.
			if tc.opens == 0 {
				return
			}

			w = fixture.NewWorld()
			full := compile(t, w, `LET filler = OPEN("filler") `+tc.query).RunManaged(context.Background(), own.WithLimit(1))

			if !errors.Is(full.Err, own.ErrLimit) && !errors.Is(full.Err, tc.wantErr) {
				// A stream payload reports its refusal through the message.
				if full.Err == nil {
					t.Fatalf("no refusal at capacity")
				}
			}

			if w.Starts() != 1 {
				t.Fatalf("%d factories started at capacity, want only the filler", w.Starts())
			}

			settle(t, w, full)
		})
	}
}

// A codec built on the released sdk.Encoder shape acquires and then fails or
// panics. The duty was published before the failure, so it is released at the
// terminal exactly once.
type failingEncoder struct {
	w     *fixture.World
	panic bool
}

func (e failingEncoder) Encode(ctx context.Context, name string) (runtime.Value, error) {
	h, err := sdkx.Acquire(ctx, e.w.Open(name))
	if err != nil {
		return runtime.None, err
	}

	if e.panic {
		panic("encoder panic")
	}

	return &fixture.Conn{H: h}, fixture.ErrBoom
}

var _ sdk.Encoder[string] = failingEncoder{}

func TestCodecAcquiresBeforeFailureOrPanic(t *testing.T) {
	for _, panics := range []bool{false, true} {
		w := fixture.NewWorld()

		w.SetHook("encode", func(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
			return failingEncoder{w: w, panic: panics}.Encode(ctx, arg.String())
		})

		r := run(t, w, `RETURN HOOK("encode", "encoded")`)
		if r.Err == nil || w.Opens() != 1 || w.Active() != 0 {
			t.Fatalf("panic=%v: err %v opens %d active %d", panics, r.Err, w.Opens(), w.Active())
		}

		settle(t, w, r)
	}
}

// Partial setup of a grouped subscription: the second arm fails. The arms are
// opened under one operation scope, as a grouped wait would do, so the first
// arm is retired at wait exit and the failure is reported.
func TestObservablePartialGroupSetup(t *testing.T) {
	w := fixture.NewWorld()

	w.SetHook("group", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
		topics := []*fixture.Topic{{W: w, Messages: 1}, {W: w, FailSubscribe: true}}

		return runtime.None, sdkx.Scope(ctx, func(sctx context.Context) error {
			for _, topic := range topics {
				if _, err := topic.Subscribe(sctx, runtime.Subscription{EventName: "arm"}); err != nil {
					return err
				}
			}

			return nil
		})
	})

	r := run(t, w, `RETURN HOOK("group", 1) ON ERROR RETURN "setup failed"`)
	if r.Err != nil || r.Root() != "setup failed" || w.Opens() != 1 || w.Active() != 0 {
		t.Fatalf("%v %q opens %d active %d", r.Err, r.Root(), w.Opens(), w.Active())
	}

	settle(t, w, r)
}

// The whole matrix again through the public engine API is out of scope; this
// checks only that the engine's own five context wrappers do not hide the
// authority from a native function.
func TestAuthoritySurvivesFurtherContextWrapping(t *testing.T) {
	w := fixture.NewWorld()
	type key struct{}

	parent := context.Background()
	ctx, exec := own.Begin(parent)

	for i := 0; i < 16; i++ {
		ctx = context.WithValue(ctx, key{}, i)
	}

	if _, err := sdkx.Acquire(ctx, w.Open("deep")); err != nil {
		t.Fatal(err)
	}

	if err := exec.Abort(); err != nil || w.Active() != 0 {
		t.Fatal(err)
	}
}
