package qual

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/x2e/fixture"
	"github.com/MontFerret/ferret/v2/pkg/x2e/harness"
)

func stop(context.Context, r.Value, r.Value) (r.Boolean, error) { return false, nil }

// Same Go type, identical four rows, same physical action. Only the producer
// knows which of these is a loan. Neither opaque view exposes a declaration.
func TestHiddenPair(t *testing.T) {
	for _, loan := range []bool{false, true} {
		t.Run(fmt.Sprintf("loan=%v", loan), func(t *testing.T) {
			ctx, end := sdk.Standalone(t.Context(), 1)
			defer end()
			w := fixture.NewWorld()
			table := &fixture.Table{W: w, Rows: 4, Closer: true}
			it, e := table.Iterate(ctx)
			if e != nil {
				t.Fatal(e)
			}
			src := x2eSource(func(context.Context) (r.Iterator, error) { return x2eOpaque{it}, nil })
			e = r.ForEach(ctx, src, stop)
			if e != nil || w.Active() != 1 {
				t.Fatal(e, w.Events())
			}
			t.Logf("exit %v, wanted releases=%d", w.Events(), map[bool]int{true: 0, false: 1}[loan])
			if loan {
				v, _, err := it.Next(ctx)
				if err != nil || v != r.Int(2) {
					t.Fatal(v, err)
				}
				h, e := lifetime.Receive(ctx, it, sdk.Private)
				if e != nil || h.End() != nil {
					t.Fatal(e)
				}
			}
			if err := end(); err != nil || w.Closes() != 1 {
				t.Fatal(err, w.Events())
			}
		})
	}
}

func TestCustody(t *testing.T) {
	ctx, end := sdk.Standalone(t.Context(), 2)
	other, done := sdk.Standalone(t.Context(), 1)
	defer done()
	w := fixture.NewWorld()
	src := &fixture.Table{W: w, Rows: 4, Closer: true}
	it, e := src.Iterate(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = r.ForEachIter(ctx, it, stop); e != nil || w.Active() != 1 {
		t.Fatal(e, w.Events())
	}
	if _, err := lifetime.Receive(other, it, sdk.Private); !errors.Is(err, sdk.ErrInvalidGrant) {
		t.Fatal(err)
	}
	if _, err := lifetime.Receive(ctx, it, sdk.Destination); !errors.Is(err, sdk.ErrInvalidGrant) {
		t.Fatal(err)
	}
	next, e := sdk.Forward(ctx, sdk.Private, it, func(_ context.Context, o sdk.Offer) (sdk.Offer, error) { return o, nil })
	if e != nil {
		t.Fatal(e)
	}
	if _, e = lifetime.Receive(ctx, it, sdk.Private); !errors.Is(e, sdk.ErrInvalidGrant) {
		t.Fatal(e)
	}
	h, e := lifetime.Receive(ctx, next, sdk.Private)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = lifetime.Receive(ctx, next, sdk.Private); !errors.Is(e, sdk.ErrInvalidGrant) {
		t.Fatal(e)
	}
	if w.Active() != 1 || h.End() != nil || w.Active() != 0 || end() != nil || w.Closes() != 1 {
		t.Fatal(w.Events())
	}
}

func TestProducerInterval(t *testing.T) {
	for _, where := range []string{"producer", "helper", "forward", "bad-view"} {
		for _, panics := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/panic=%t", where, panics), func(t *testing.T) {
				ctx, end := sdk.Standalone(t.Context(), 1)
				defer end()
				w := fixture.NewWorld()
				var saved context.Context
				fail := func(op context.Context, o sdk.Offer) (sdk.Offer, error) {
					saved = op
					if panics {
						panic(fixture.ErrBoom)
					}
					if where == "bad-view" {
						return sdk.Offer{}, nil
					}
					return o, fixture.ErrBoom
				}
				produce := func() (sdk.Offer, error) {
					return sdk.Declare(ctx, sdk.Private, func(op context.Context, o sdk.Offer) (sdk.Offer, error) {
						if _, e := private(op, w.Open("inside")); e != nil {
							return o, e
						}
						if where == "helper" {
							return fail(op, o)
						}
						if where == "forward" {
							return o, nil
						}
						saved = op
						if panics {
							panic(fixture.ErrBoom)
						}
						if where == "bad-view" {
							return sdk.Offer{}, nil
						}
						return o, fixture.ErrBoom
					})
				}
				func() {
					defer func() {
						p := recover()
						if panics && p != fixture.ErrBoom || !panics && p != nil {
							t.Fatalf("panic %v", p)
						}
					}()
					o, e := produce()
					if where == "forward" && e == nil {
						_, e = sdk.Forward(ctx, sdk.Private, o, fail)
					}
					if where == "bad-view" {
						if !errors.Is(e, sdk.ErrInvalidGrant) {
							t.Fatal(e)
						}
					} else if !errors.Is(e, fixture.ErrBoom) {
						t.Fatal(e)
					}
				}()
				if saved == nil || w.Active() != 0 || w.Closes() != 1 {
					t.Fatal(w.Events())
				}
				if _, e := sdk.Acquire(saved, w.Open("wrong")); !errors.Is(e, sdk.ErrExpiredAuthority) {
					t.Fatal(e)
				}
				if _, e := sdk.Acquire(ctx, w.Open("next")); e != nil || w.Starts() != 2 {
					t.Fatal(e, w.Events())
				}
			})
		}
	}
}

func TestReadIdentityAndExpiry(t *testing.T) {
	type label struct{}
	root, end := sdk.Standalone(t.Context(), 2)
	defer end()
	op, o := declareChild(t, root)
	read, cancel := context.WithTimeout(context.WithValue(root, label{}, 7), time.Minute)
	defer cancel()
	req, stopRead := context.WithCancelCause(read)
	projected := sdk.ReadContext(op, req)
	d, _ := req.Deadline()
	got, has := projected.Deadline()
	if !has || !got.Equal(d) || projected.Done() != req.Done() || projected.Value(label{}) != 7 {
		t.Fatal("lost read context")
	}
	w := fixture.NewWorld()
	if _, e := private(projected, w.Open("cursor")); e != nil {
		t.Fatal(e)
	}
	stopRead(fixture.ErrBoom)
	if !errors.Is(context.Cause(projected), fixture.ErrBoom) {
		t.Fatal("cause")
	}
	if _, e := private(projected, w.Open("wrong")); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	h, e := lifetime.Receive(root, o, sdk.Private)
	if e != nil || h.End() != nil {
		t.Fatal(e)
	}
	if _, e := private(sdk.ReadContext(op, root), w.Open("stale")); !errors.Is(e, sdk.ErrExpiredAuthority) || w.Starts() != 1 {
		t.Fatal(e, w.Events())
	}
}

func TestIndependentEscape(t *testing.T) {
	w := fixture.NewWorld()
	src := &fixture.Table{W: w, Rows: 2, Name: "cursor", Lazy: true, AcquireRows: true}
	// Use the root inside Iterate, after declaring the private lifetime.
	var root context.Context
	m, e := harness.Compile("LET x = SAVEX() RETURN (FOR v IN @src LIMIT 1 RETURN v)", map[string]r.Value{"src": src}, func(f r.FunctionDefs) {
		f.A0().Add("SAVEX", func(c context.Context) (r.Value, error) { root = c; return r.Int(1), nil })
	})
	if e != nil {
		t.Fatal(e)
	}
	defer m.VM.Close()
	src.OnIterate = func(context.Context) {
		if root == nil {
			t.Fatal("missing root")
		}
		if _, e := sdk.Acquire(root, w.Open("unrelated")); e != nil {
			t.Fatal(e)
		}
	}
	res, e := m.Run(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	v, e := res.Root().(r.List).At(t.Context(), 0)
	if e != nil || v.(*fixture.Conn).H.Use() != nil || w.Released("cursor") != 1 || w.Released("unrelated") != 0 || !w.Before("open:unrelated", "open:cursor") {
		t.Fatal(e, w.Events())
	}
	t.Log(w.Events())
	if e = res.Close(); e != nil || w.Active() != 0 || len(w.Doubles()) != 0 || v.(*fixture.Conn).H.Use() == nil {
		t.Fatal(e, w.Events())
	}
}

func TestPrivateBarrierProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root, end := sdk.Standalone(context.Background(), 3)
		w := fixture.NewWorld()
		entered, allow, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			done <- sdk.Scope(root, func(op context.Context) error {
				_, e := private(op, func(c context.Context) (*fixture.Handle, func() error, error) {
					h, release, err := w.Open("private")(c)
					return h, func() error { close(entered); <-allow; return release() }, err
				})
				return e
			})
		}()
		<-entered
		if _, e := sdk.Acquire(root, w.Open("unrelated")); e != nil {
			t.Fatal(e)
		}
		close(allow)
		if e := <-done; e != nil || w.Active() != 1 || w.Released("private") != 1 {
			t.Fatal(e, w.Events())
		}
		if e := end(); e != nil || w.Active() != 0 {
			t.Fatal(e, w.Events())
		}
	})
}

func TestScan(t *testing.T) {
	for _, lazy := range []bool{true, false} {
		ctx, end := sdk.Standalone(t.Context(), 1)
		w := fixture.NewWorld()
		src := &fixture.Table{W: w, Rows: 8, Lazy: lazy, Closer: true}
		n, e := collections.Count(ctx, src)
		if e != nil || n != r.Int(8) || w.Active() != 0 || w.Starts() != 1 || w.Closes() != 1 {
			t.Fatal(e, n, w.Events())
		}
		if e = end(); e != nil || w.Closes() != 1 {
			t.Fatal(e, w.Events())
		}
	}
}
