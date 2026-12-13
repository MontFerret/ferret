package lab

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

func TestReadsQueriesAndClone(t *testing.T) {
	p := &provider{loan: &view{Value: runtime.Int(7)}}
	out, err := Run(t.Context(), 5, nil, func(ctx context.Context) error {
		var a runtime.KeyReadable = p
		var b runtime.IndexReadable = p
		v, err := a.Get(ctx, runtime.ZeroInt)
		must(t, err)
		if v != p.loan {
			t.Fatal(v)
		}

		v, err = b.At(ctx, 0)
		must(t, err)
		if v != p.loan {
			t.Fatal(v)
		}

		for _, fn := range []func(runtime.Int) (runtime.Value, bool, error){
			func(i runtime.Int) (runtime.Value, bool, error) { return p.Lookup(ctx, i) },
			func(i runtime.Int) (runtime.Value, bool, error) { return p.LookupAt(ctx, i) },
		} {
			for _, i := range []runtime.Int{-1, -2, -3, 1} {
				value, ok, err := fn(i)
				if i == -3 {
					expect(t, err, errWork)

					continue
				}

				must(t, err)
				if ok != (i != -1) || i < 0 && value != runtime.None || i == 1 && value.(*view).closed {
					t.Fatal(i, value, ok)
				}
			}
		}

		clone, err := runtime.CloneOrCopy(ctx, p)
		must(t, err)
		if clone.(*provider).loan == p.loan {
			t.Fatal("borrowed clone")
		}

		list, err := p.Query(ctx, runtime.Query{Expression: "outer"})
		must(t, err)
		child, err := list.At(ctx, 1)
		must(t, err)
		if child.(*view).closed {
			t.Fatal("lost nested backing")
		}

		_, err = p.QueryCount(ctx, runtime.Query{})
		expect(t, err, ErrFull)

		return nil
	})
	must(t, err)
	if len(p.views) != 5 {
		t.Fatal(len(p.views))
	}

	for _, v := range p.views {
		if v.closed {
			t.Fatal("premature")
		}
	}

	must(t, out.Close())
	for _, v := range p.views {
		if !v.closed {
			t.Fatal("leak")
		}
	}

	if p.loan.closed {
		t.Fatal("application closed")
	}
}

func TestSetter(t *testing.T) {
	for _, panicSet := range []bool{false, true} {
		p := &provider{panicSet: panicSet}
		out, err := Run(t.Context(), 1, nil, func(ctx context.Context) error {
			set := func() { expect(t, p.Set(ctx, runtime.None, runtime.None), errWork) }
			if panicSet {
				panics(t, set)
			} else {
				set()
			}

			refused(t, ctx, ErrFull)

			return nil
		})
		must(t, err)
		if p.stored.(*view).closed {
			t.Fatal("escaped dead")
		}

		must(t, out.Close())
		if !p.stored.(*view).closed {
			t.Fatal("unowned")
		}
	}
}

// A generic consumer never tests the returned value for Close. Only the
// provider knows which backing was acquired. Explicitly designate one
// construction region for publication, separate from transient work.
func TestReverse(t *testing.T) {
	for _, bad := range []bool{false, true} {
		p := &provider{Array: runtime.NewArrayWith(runtime.Int(1), runtime.Int(2)), loan: &view{Value: runtime.ZeroInt}}
		if bad {
			p.nextFailure = errWork
		}

		out, err := Run(t.Context(), 2, nil, func(ctx context.Context) error {
			err := Build(ctx, func(op context.Context) error {
				dst, err := collections.Reverse(op, p)
				if err != nil {
					return err
				}

				if dst != p.destination {
					t.Fatal("wrong family")
				}

				first, err := p.destination.Array.At(op, 0)
				must(t, err)
				if first != p.views[1] {
					t.Fatal("wrong order")
				}

				return nil
			})
			if bad {
				expect(t, err, errWork)
				if !p.destination.loan.closed {
					t.Fatal("no rollback")
				}

				return nil
			}

			return err
		})
		must(t, err)
		if p.destination.loan.closed != bad {
			t.Fatal("wrong end")
		}

		must(t, out.Close())
		for _, v := range p.views {
			if !v.closed {
				t.Fatal("leak")
			}
		}

		if p.loan.closed {
			t.Fatal("closed member")
		}
	}
}

func TestTraversal(t *testing.T) {
	for _, loan := range []bool{false, true} {
		for _, exit := range []string{"eof", "stop", "error", "cancel", "panic", "mixed"} {
			s := &traversal{loan: loan, source: new(provider), freshRows: true}
			s.cursor = &cursor{parent: s}
			out, err := Run(t.Context(), 5, nil, func(ctx context.Context) error {
				child, cancel := context.WithCancel(ctx)
				defer cancel()
				var first *view
				read := func() {
					err := scan(child, s, func(_ context.Context, v, k runtime.Value) (runtime.Boolean, error) {
						if v == k || k.(*view).closed {
							t.Fatal("bad row")
						}

						if first == nil {
							first = v.(*view)
						}

						switch exit {
						case "stop":
							return false, nil
						case "error":
							return false, errWork
						case "cancel":
							cancel()
						case "panic":
							panic(errWork)
						case "mixed":
							s.cursor.fault = errors.Join(io.EOF, errWork)
						}

						return true, nil
					})
					switch exit {
					case "error", "mixed":
						expect(t, err, errWork)
					case "cancel":
						expect(t, err, context.Canceled)
					default:
						must(t, err)
					}
				}
				if exit == "panic" {
					panics(t, read)
				} else {
					read()
				}

				if first == nil || first.closed || first.String() != "1" {
					t.Fatal("row expired")
				}

				if loan && s.cursor.closed != 0 || !loan && s.cursor.closed != 1 {
					t.Fatal("wrong cursor lifetime")
				}

				return nil
			})
			must(t, err)
			must(t, out.Close())
			for _, v := range s.source.views {
				if !v.closed {
					t.Fatal("live row")
				}
			}
		}
	}
}

func TestCompoundAndLegacy(t *testing.T) {
	loan := &traversal{loan: true}
	loan.cursor = &cursor{parent: loan}
	_, err := collections.Count(t.Context(), loan)
	must(t, err)
	if loan.cursor.closed != 1 {
		t.Fatal("legacy negative control changed")
	}

	out, err := Run(t.Context(), 1, nil, func(ctx context.Context) error {
		s := &traversal{source: new(provider)}
		_, err := s.Iterate(ctx)
		expect(t, err, ErrInvalid)
		if s.cursor != nil {
			t.Fatal("entered without scope")
		}

		for _, convert := range []string{"list", "map", "count", "full"} {
			must(t, WithScope(ctx, func(op context.Context) error {
				switch convert {
				case "list":
					_, err := runtime.ToList(op, s)

					return err
				case "map":
					_, err := runtime.ToMap(op, s)

					return err
				case "count":
					// The legacy Count closes a closable iterator even if the
					// provider has explicitly registered it for private cleanup.
					n, err := collections.Count(op, s)
					if n != runtime.Int(2) {
						t.Fatal(n)
					}

					return err
				default:
					s.freshRows = true
					_, err := runtime.ToList(op, s)
					expect(t, err, ErrFull)
					if len(s.source.views) != 0 {
						t.Fatal("indirect open")
					}

					return nil
				}
			}))
			want := 1
			if convert == "count" {
				want = 2
			}

			if s.cursor.closed != want {
				t.Fatalf("%s got %d", convert, s.cursor.closed)
			}
		}

		return nil
	})
	must(t, err)
	must(t, out.Close())
}

func scan(ctx context.Context, s runtime.Iterable, visit runtime.Predicate) error {
	return WithScope(ctx, func(op context.Context) error {
		c, err := s.Iterate(op)
		if err != nil {
			return err
		}

		return runtime.ForEachIter(op, c, visit)
	})
}
