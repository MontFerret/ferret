package session

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	j "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	m "github.com/MontFerret/ferret/v2/pkg/encoding/msgpack"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/encodingownership"
	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/materialization"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type (
	borrowedProbe struct {
		runtime.Value
		fault         error
		closes, reads int
	}
	hookCodec struct {
		j.Codec
		hook encoding.PreEncoderHook
	}
)

func (p *borrowedProbe) Close() error { p.closes++; return nil }
func (p *borrowedProbe) read() error {
	p.reads++
	if p.closes != 0 {
		return errors.New("access after release")
	}
	return p.fault
}
func (p *borrowedProbe) MarshalJSON() ([]byte, error)    { return []byte("7"), p.read() }
func (p *borrowedProbe) MarshalMsgpack() ([]byte, error) { return []byte{7}, p.read() }
func (c hookCodec) EncodeWith() encoding.EncoderConfigurer {
	return c.Codec.EncodeWith().PreHook(c.hook)
}

func TestDetachedEncodingBorrowsValues(t *testing.T) {
	for _, codec := range []encoding.Codec{j.Default, m.Default} {
		for _, shape := range []string{"root", "aliases", "map", "opaque"} {
			for _, outcome := range []string{"success", "error", "missing", "cancel"} {
				if shape == "opaque" && codec.ContentType() != j.ContentType {
					continue
				} // HostValue delegates JSON marshaling.
				t.Run(codec.ContentType()+"/"+shape+"/"+outcome, func(t *testing.T) {
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					parent := encodingownership.WithValueAdopter(ctx, func(runtime.Value, bool) { t.Fatal("inherited legacy discovery") })
					key := &borrowedProbe{Value: runtime.String("key")}
					leaf := &borrowedProbe{Value: runtime.String("leaf")}
					var root runtime.Value = leaf
					wantReads := 1
					switch shape {
					case "aliases":
						root = runtime.NewArrayWith(leaf, runtime.NewArrayWith(leaf))
						wantReads = 2
					case "map":
						root = &abandonmentMap{Object: runtime.NewObjectWith(map[string]runtime.Value{"key": leaf}), key: key, value: leaf}
					case "opaque":
						root = sdk.NewHostValue(leaf)
					}
					registry := encoding.NewRegistry(codec)
					media := codec.ContentType()
					var wantErr error
					switch outcome {
					case "error":
						wantErr = errors.New("marshal failed")
						leaf.fault = wantErr
						wantReads = 1
					case "missing":
						media = "application/x-missing"
						wantErr = encoding.ErrCodecNotFound
						wantReads = 0
					case "cancel":
						cancel()
						wantErr = context.Canceled
						wantReads = 0
					}
					r := detachValue(t, root)
					if r.Root() != root {
						t.Fatal("inspection changed the root")
					}
					content, err := MaterializeDetached(parent, registry, media, r)
					if !errors.Is(err, wantErr) || leaf.reads != wantReads {
						t.Fatalf("reads=%d want %d, err=%v want %v", leaf.reads, wantReads, err, wantErr)
					}
					if outcome == "success" && (content == nil || len(content.Data) == 0 || !content.Metadata.LengthKnown) {
						t.Fatalf("content %v", content)
					}
					if outcome == "error" && shape == "aliases" && (content == nil || len(content.Data) == 0 || content.Metadata.LengthKnown) {
						t.Fatalf("missing partial representation %v", content)
					}
					if err := r.Close(); err != nil {
						t.Fatal(err)
					}
					leaf.fault = nil
					if err := leaf.read(); err != nil {
						t.Fatal(err)
					}
					if err := key.read(); err != nil {
						t.Fatal(err)
					}
				})
			}
		}
	}
}

func TestDetachedDecoratedMaterializer(t *testing.T) {
	sentinel := errors.New("decorator failed")
	loan := &borrowedProbe{Value: runtime.String("loan")}
	managed := &borrowedProbe{Value: runtime.String("fresh")}
	var starts int
	var retained runtime.CallContext
	codec := hookCodec{hook: func(ctx context.Context, v runtime.Value) error {
		if v != loan {
			return nil
		}
		call, ok := ctx.(runtime.CallContext)
		if !ok {
			t.Fatal("missing materializer capability")
		}
		retained = call
		held, err := sdk.AcquireHost(call, func() (*borrowedProbe, error) { starts++; return managed, nil })
		if err != nil {
			t.Fatal(err)
		}
		if err := held.Target().read(); err != nil {
			t.Fatal(err)
		}
		return sentinel
	}}
	result := detachValue(t, runtime.NewArrayWith(loan))
	content, err := MaterializeDetached(t.Context(), encoding.NewRegistry(codec), codec.ContentType(), result)
	if !errors.Is(err, sentinel) || content == nil || string(content.Data) != "[" || starts != 1 || managed.closes != 0 {
		t.Fatalf("content=%v err=%v starts=%d releases=%d", content, err, starts, managed.closes)
	}
	if err := retained.Adopt(nil); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatal(err)
	}
	if err := result.Close(); err != nil {
		t.Fatal(err)
	}
	if managed.closes != 1 || loan.closes != 0 {
		t.Fatalf("managed %d borrowed %d", managed.closes, loan.closes)
	}
}

// Explicit traversal takes the producer's cursor grant. An undeclared iterable
// is a loan, a fresh cursor is reserved against the result's account and
// settled at encoder exit, and a host that substitutes the visitor context
// neither blocks the acquisition nor gains authority through it.
func TestDetachedEncodingHonorsCursorGrants(t *testing.T) {
	for _, codec := range []encoding.Codec{j.Default, m.Default} {
		// Host ForEach deliberately invokes its visitor with a different context.
		wrap := func(source runtime.Value) runtime.Value {
			return &abandonmentMap{Object: runtime.NewObjectWith(map[string]runtime.Value{"cursor": source}), key: runtime.String("cursor"), value: source}
		}
		t.Run(codec.ContentType()+"/undeclared loan", func(t *testing.T) {
			source := &abandonmentIterable{Value: runtime.String("iterable"), item: runtime.String("x")}
			result := detachValue(t, wrap(source))
			content, err := MaterializeDetached(t.Context(), encoding.NewRegistry(codec), codec.ContentType(), result)
			if err != nil || content == nil || source.iterates != 1 || source.nexts != 2 {
				t.Fatalf("err=%v content=%v iterates=%d reads=%d", err, content, source.iterates, source.nexts)
			}
			if err := result.Close(); err != nil {
				t.Fatal(err)
			}
		})
		t.Run(codec.ContentType()+"/fresh grant", func(t *testing.T) {
			var cursor *countedCursor
			var factoryCtx context.Context
			source := &grantIterable{Value: runtime.String("iterable"), grant: func(context.Context) (runtime.CursorGrant, error) {
				return runtime.FreshCursor(func(ctx context.Context) (runtime.Iterator, error) {
					factoryCtx = ctx
					cursor = &countedCursor{item: runtime.String("x")}
					return cursor, nil
				}), nil
			}}
			result := detachValue(t, wrap(source))
			content, err := MaterializeDetached(t.Context(), encoding.NewRegistry(codec), codec.ContentType(), result)
			if err != nil || content == nil || source.iterates != 0 || cursor == nil || cursor.nexts != 2 {
				t.Fatalf("err=%v content=%v iterates=%d cursor=%v", err, content, source.iterates, cursor)
			}
			if cursor.closes != 1 {
				t.Fatalf("fresh cursor closes=%d before result close, want settlement at encoder exit", cursor.closes)
			}
			if _, ok := factoryCtx.(runtime.CallContext); ok {
				t.Fatal("replaced visitor context carried admission authority")
			}
			if err := result.Close(); err != nil || cursor.closes != 1 {
				t.Fatalf("result close=%v closes=%d", err, cursor.closes)
			}
		})
		t.Run(codec.ContentType()+"/fresh grant at capacity", func(t *testing.T) {
			opens := 0
			source := &grantIterable{Value: runtime.String("iterable"), grant: func(context.Context) (runtime.CursorGrant, error) {
				return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
					opens++
					return &countedCursor{item: runtime.String("x")}, nil
				}), nil
			}}
			result := detachValue(t, wrap(source))
			releases := 0
			held := runtime.NewAcquisition(func() error { releases++; return nil })
			if err := result.Adopt(held); err != nil {
				t.Fatal(err)
			}
			_, err := MaterializeDetached(t.Context(), encoding.NewRegistry(codec), codec.ContentType(), result)
			if !errors.Is(err, runtime.ErrAcquisitionLimit) || opens != 0 {
				t.Fatalf("err=%v opens=%d; the budget must reject before the factory runs", err, opens)
			}
			if err := result.Close(); err != nil || releases != 1 {
				t.Fatalf("result close=%v releases=%d", err, releases)
			}
		})
	}
}

func TestMaterializerBorrowsIteratorYields(t *testing.T) {
	// This converter receives a known borrowed cursor directly. No Iterate
	// factory or inferred cursor cleanup participates.
	leaf := &borrowedProbe{Value: runtime.String("row")}
	cursor := &abandonmentIterable{Value: runtime.String("cursor"), item: leaf}
	r := detachValue(t, cursor)
	got, err := materialization.Materialize(t.Context(), r, func(ctx runtime.CallContext, v runtime.Value) (string, error) {
		item, _, err := v.(runtime.Iterator).Next(ctx)
		return item.String(), err
	})
	if err != nil || got != "row" || cursor.nexts != 1 || cursor.iterates != 0 {
		t.Fatalf("got=%q err=%v cursor=%v", got, err, cursor)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := leaf.read(); err != nil {
		t.Fatal(err)
	}
}

func TestDetachedEncodingKeepsAcquiredAliasesLive(t *testing.T) {
	for _, nested := range []bool{false, true} {
		probe := &borrowedProbe{Value: runtime.String("managed")}
		owner, err := ownership.NewExecution(1)
		if err != nil {
			t.Fatal(err)
		}
		handle, err := invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (*sdk.HostResource[*borrowedProbe], error) {
			return sdk.AcquireHost(call, func() (*borrowedProbe, error) { return probe, nil })
		})
		if err != nil {
			t.Fatal(err)
		}
		var root runtime.Value = handle
		wantReads := 1
		if nested {
			root = runtime.NewArrayWith(handle, handle.Copy())
			wantReads = 2
		}
		r, err := materialization.Detach(root, owner)
		if err != nil {
			t.Fatal(err)
		}
		codec := hookCodec{hook: func(context.Context, runtime.Value) error { return nil }}
		content, err := MaterializeDetached(t.Context(), encoding.NewRegistry(codec), codec.ContentType(), r)
		if err != nil || probe.reads != wantReads || probe.closes != 0 {
			t.Fatalf("encoding %v, reads %d closes %d", err, probe.reads, probe.closes)
		}
		if err := probe.read(); err != nil {
			t.Fatal(err)
		}
		if err := r.Close(); err != nil || probe.closes != 1 {
			t.Fatalf("cleanup %v, releases %d", err, probe.closes)
		}
		want := "7"
		if nested {
			want = "[7,7]"
		}
		if content == nil || string(content.Data) != want {
			t.Fatalf("detached bytes %v", content)
		}
	}
}

type substitutedVisitor struct {
	*runtime.Object
	ctx context.Context
}

func (v *substitutedVisitor) ForEach(_ context.Context, visit runtime.KeyReadablePredicate) error {
	_, err := visit(v.ctx, runtime.Int(7), runtime.String("key"))
	return err
}

func TestDetachedCodecHookVisitorContexts(t *testing.T) {
	type rowKey struct{}
	for _, base := range []encoding.Codec{j.Default, m.Default} {
		foreign := detachValue(t, runtime.None)
		_, err := materialization.Materialize(t.Context(), foreign, func(other runtime.CallContext, _ runtime.Value) (int, error) {
			for _, replace := range []bool{false, true} {
				var own runtime.CallContext
				root := &substitutedVisitor{Object: runtime.NewObjectWith(map[string]runtime.Value{"key": runtime.Int(7)})}
				result := detachValue(t, root)
				var calls, closed int
				configured := base.EncodeWith().PreHook(func(ctx context.Context, v runtime.Value) error {
					if v == root {
						own = ctx.(runtime.CallContext)
						if replace {
							root.ctx = other
						} else {
							root.ctx = context.WithValue(ctx, rowKey{}, "row")
						}
						return nil
					}
					if v != runtime.Int(7) {
						return nil
					}
					if _, ok := ctx.(runtime.CallContext); ok {
						t.Fatal("replacement visitor granted adoption authority")
					}
					if ctx.Done() != root.ctx.Done() || context.Cause(ctx) != context.Cause(root.ctx) {
						t.Fatal("lost visitor cancellation")
					}
					if _, err := sdk.Acquire(runtime.NewDirectCallContext(ctx), func() (*runtime.Acquisition, error) {
						t.Fatal("visitor started an unauthorized factory")
						return nil, nil
					}); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("visitor admission: %v", err)
					}
					if !replace && ctx.Value(rowKey{}) != "row" {
						t.Fatal("lost visitor presentation context")
					}
					_, err := sdk.Acquire(own, func() (*runtime.Acquisition, error) {
						calls++
						return runtime.NewAcquisition(func() error { closed++; return nil }), nil
					})
					return err
				}).Encoder().(encoding.Codec)
				_, err := MaterializeDetached(t.Context(), encoding.NewRegistry(configured), configured.ContentType(), result)
				if err != nil || calls != 1 || closed != 0 {
					t.Fatalf("encode %v starts %d releases %d", err, calls, closed)
				}
				if err := result.Close(); err != nil || closed != 1 {
					t.Fatalf("wrong owner: result close %v releases %d", err, closed)
				}
			}
			return 0, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := foreign.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

type failingMaterializerCursor struct {
	failure error
	countedCursor
}

func (c *failingMaterializerCursor) Close() error {
	c.closes++
	return c.failure
}

func TestStagedMaterializerRoutesPrivateUnwind(t *testing.T) {
	work, release := errors.New("conversion"), errors.New("cursor release")
	cursor := &failingMaterializerCursor{failure: release}
	source := &grantIterable{Value: runtime.String("borrowed"), grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) { return cursor, nil }), nil
	}}
	result := detachValue(t, source)
	defer result.Close()
	outer := cleanup.NewScope(func(err error) { t.Fatalf("unexpected reporter call %v", err) })
	var payload any
	func() {
		defer func() { payload = recover() }()
		_, _ = materialization.Materialize(cleanup.WithScope(t.Context(), outer), result, func(call runtime.CallContext, root runtime.Value) (int, error) {
			return 0, runtime.ForEach(call, root.(runtime.Iterable), func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { panic(work) })
		})
	}()
	if payload != work || cursor.closes != 1 || !errors.Is(outer.Seal(), release) {
		t.Fatalf("payload %v, closes %d", payload, cursor.closes)
	}
	if err := result.Close(); err != nil || cursor.closes != 1 {
		t.Fatalf("close %v, cursor closes %d", err, cursor.closes)
	}
}
