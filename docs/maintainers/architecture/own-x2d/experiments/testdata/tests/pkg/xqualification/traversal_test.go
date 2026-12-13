package xqualification

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	json "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	msg "github.com/MontFerret/ferret/v2/pkg/encoding/msgpack"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

var injected = errors.New("injected failure")

type (
	source struct {
		r.Value
		w, row                           witness
		scope                            context.Context
		lazy, loan, self, publish, alias bool
		reads, extra                     int
		enter, allow                     chan struct{}
		fault                            string
	}
	cursor  struct{ src *source }
	wrapper struct {
		r.Iterator
		w *witness
	}
)

func fixture() *source         { return &source{Value: r.Int(0)} }
func (s *source) Close() error { return s.w.close() }
func (s *source) Iterate(ctx context.Context) (r.Iterator, error) {
	s.scope = ctx
	if s.enter != nil {
		close(s.enter)
		<-s.allow
	}
	if !s.loan && !s.lazy {
		_, _, err := sdk.AcquireGrant(ctx, sdk.Private, s.w.open)
		if err != nil {
			return nil, err
		}
	}
	if s.fault == "create" {
		return nil, injected
	}
	if s.self {
		return s, nil
	}
	it := &cursor{s}
	if s.alias {
		return &wrapper{it, &s.w}, nil
	}
	return it, nil
}
func (c *cursor) Next(ctx context.Context) (r.Value, r.Value, error) { return c.src.Next(ctx) }
func (c *cursor) Close() error                                       { return c.src.Close() }
func (c *wrapper) Close() error                                      { return c.w.close() }
func (s *source) Next(ctx context.Context) (r.Value, r.Value, error) {
	if s.reads > s.extra {
		return r.None, r.None, io.EOF
	}
	s.reads++
	if s.lazy {
		_, _, e := sdk.AcquireGrant(ctx, sdk.Private, s.w.open)
		if e != nil {
			return nil, nil, e
		}
	}
	if s.w.closes.Load() != 0 {
		return nil, nil, errors.New("cursor already closed")
	}
	if s.fault == "read" {
		return nil, nil, injected
	}
	if s.fault == "panic" {
		panic("boom")
	}
	if s.publish {
		if _, e := sdk.Acquire(ctx, s.row.open); e != nil {
			return nil, nil, e
		}
		return &view{r.Int(7), &s.row}, r.String("k"), nil
	}
	return r.Int(7), r.String("k"), nil
}

type view struct {
	r.Value
	w *witness
}

func (v *view) use() bool    { return v.w.opens.Load() == 1 && v.w.closes.Load() == 0 }
func (v *view) Close() error { return v.w.close() }

func scan(c context.Context, s *source) error {
	return r.ForEach(c, s, func(context.Context, r.Value, r.Value) (r.Boolean, error) { return false, nil })
}

func TestCX05CX06ConsumerMatrix(t *testing.T) {
	for _, consumer := range []string{"foreach", "count", "list", "map", "decode", "json", "msgpack"} {
		for _, kind := range []string{"borrowed", "self", "fresh", "lazy", "alias", "create", "read", "panic"} {
			t.Run(consumer+"/"+kind, func(t *testing.T) {
				c, end := sdk.Standalone(t.Context(), 2)
				s := fixture()
				s.loan = kind == "self" || kind == "borrowed"
				s.self = kind == "self"
				s.lazy = kind == "lazy"
				s.alias = kind == "alias"
				s.fault = kind
				run := func() {
					var e error
					switch consumer {
					case "foreach":
						e = scan(c, s)
					case "count":
						_, e = collections.Count(c, s)
					case "list":
						_, e = r.ToList(c, s)
					case "map":
						_, e = r.ToMap(c, s)
					case "decode":
						var a []int
						e = sdk.Decode(c, s, &a)
					case "json":
						_, e = encoding.EncodeBytes(c, json.Default, s)
					case "msgpack":
						_, e = encoding.EncodeBytes(c, msg.Default, s)
					}
					if kind == "read" || kind == "create" {
						want(t, e, injected)
					} else {
						ok(t, e)
					}
				}
				if kind == "panic" {
					caught(t, run)
				} else {
					run()
				}
				if s.scope == nil {
					t.Fatal("skipped traversal")
				}
				refused(t, s.scope, sdk.ErrExpiredAuthority)
				n := int32(1)
				if s.loan {
					n = 0
				}
				s.w.check(t, n, n)
				ok(t, end())
				s.w.check(t, n, n)
			})
		}
	}
}

func TestUnrelatedAndPublishedRows(t *testing.T) {
	c, end := sdk.Standalone(t.Context(), 3)
	s := fixture()
	s.enter = make(chan struct{})
	s.allow = make(chan struct{})
	s.publish = true
	s.lazy = true
	done := make(chan error, 1)
	var row *view
	go func() {
		done <- r.ForEach(c, s, func(_ context.Context, v, _ r.Value) (r.Boolean, error) { row = v.(*view); return false, nil })
	}()
	<-s.enter
	unrelated := new(witness)
	_, e := sdk.Acquire(c, unrelated.open)
	ok(t, e)
	close(s.allow)
	ok(t, <-done)
	s.w.check(t, 1, 1)
	unrelated.check(t, 1, 0)
	if row == nil || !row.use() {
		t.Fatal("row lost")
	}
	refused(t, s.scope, sdk.ErrExpiredAuthority)
	ok(t, end())
	unrelated.check(t, 1, 1)
	s.row.check(t, 1, 1)
	if row.use() {
		t.Fatal("row survived disposal")
	}
}

type backing struct {
	*r.Array
	w, scratch *witness
	mode       string
	cancel     context.CancelFunc
}

func (b *backing) New(ctx context.Context) (r.List, error) {
	_, _, e := sdk.AcquireGrant(ctx, sdk.Private, b.scratch.open)
	if e != nil {
		return nil, e
	}
	_, _, e = sdk.AcquireGrant(ctx, sdk.Destination, b.w.open)
	if e != nil {
		return nil, e
	}
	return &backing{r.NewArray(0), b.w, b.scratch, b.mode, b.cancel}, nil
}
func (b *backing) Close() error { return b.w.close() }
func (b *backing) At(ctx context.Context, i r.Int) (r.Value, error) {
	if b.mode == "at" && i == 0 {
		return nil, injected
	}
	return b.Array.At(ctx, i)
}
func (b *backing) Append(ctx context.Context, v r.Value) error {
	if e := b.Array.Append(ctx, v); e != nil {
		return e
	}
	switch b.mode {
	case "panic":
		panic("boom")
	case "append":
		return injected
	case "cancel":
		b.cancel()
	}
	return nil
}

func TestDestinationRollback(t *testing.T) {
	for _, mode := range []string{"ok", "at", "append", "panic", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			c, end := sdk.Standalone(parent, 2)
			b := &backing{r.NewArrayWith(r.Int(1), r.Int(2)), new(witness), new(witness), mode, cancel}
			run := func() {
				dst, e := collections.Reverse(c, b)
				switch mode {
				case "ok":
					ok(t, e)
					v, e := dst.(r.List).At(c, 0)
					if v != r.Int(2) || e != nil {
						t.Fatal(v, e)
					}
				case "cancel":
					want(t, e, context.Canceled)
				default:
					want(t, e, injected)
				}
			}
			if mode == "panic" {
				caught(t, run)
			} else {
				run()
			}
			b.scratch.check(t, 1, 1)
			if mode == "ok" {
				b.w.check(t, 1, 0)
			} else {
				b.w.check(t, 1, 1)
			}
			ok(t, end())
			b.w.check(t, 1, 1)
		})
	}
}

type setter struct {
	r.Value
	stored *view
	fail   bool
}

func (s *setter) Set(ctx context.Context, k, v r.Value) error {
	w := new(witness)
	_, g, e := sdk.AcquireGrant(ctx, sdk.Private, w.open)
	if e != nil {
		return e
	}
	if e = g.Publish(ctx); e != nil {
		return e
	}
	s.stored = &view{v, w}
	if s.fail {
		panic("boom")
	}
	return injected
}

func TestCX07PublishBeforeMutation(t *testing.T) {
	for _, fail := range []bool{false, true} {
		c, end := sdk.Standalone(t.Context(), 1)
		s := setter{Value: r.Int(4), fail: fail}
		var dst r.KeyWritable = &s
		run := func() {
			want(t, sdk.Scope(c, func(op context.Context) error { return dst.Set(op, r.String("k"), r.Int(7)) }), injected)
		}
		if fail {
			caught(t, run)
		} else {
			run()
		}
		if !s.stored.use() {
			t.Fatal("publication lost")
		}
		refused(t, c, sdk.ErrResourceLimit)
		ok(t, end())
		s.stored.w.check(t, 1, 1)
	}
}
