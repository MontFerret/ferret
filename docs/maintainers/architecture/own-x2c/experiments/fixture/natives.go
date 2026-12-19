package fixture

import (
	"context"
	"errors"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/sdkx"
)

// Register installs the host functions. Every one of them has a released
// alpha.64 signature: func(context.Context, ...runtime.Value) (runtime.Value, error).
func (w *World) Register(fns runtime.FunctionDefs) {
	w.registerProducers(fns)
	w.registerConsumers(fns)
	w.registerControl(fns)
}

func (w *World) registerProducers(fns runtime.FunctionDefs) {
	fns.A0().
		Add("APP", func(context.Context) (runtime.Value, error) {
			// Borrowed: the application owns it, nothing is registered.
			return &Conn{H: w.App}, nil
		}).
		Add("PROVIDER", func(context.Context) (runtime.Value, error) {
			return &Provider{W: w}, nil
		}).
		Add("STORE", func(context.Context) (runtime.Value, error) {
			return &Store{W: w}, nil
		})

	fns.A1().
		Add("OPEN", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			h, err := sdkx.Acquire(ctx, w.Open(name.String()))
			if err != nil {
				return runtime.None, err
			}

			return &Conn{H: h}, nil
		}).
		Add("OPEN_THEN_FAIL", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			// The duty is published before the callback fails.
			if _, err := sdkx.Acquire(ctx, w.Open(name.String())); err != nil {
				return runtime.None, err
			}

			return runtime.None, ErrBoom
		}).
		Add("OPEN_PRIVATE_THEN_FAIL", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			return runtime.None, sdkx.Scope(ctx, func(ctx context.Context) error {
				if _, err := sdkx.Acquire(ctx, w.Open(name.String())); err != nil {
					return err
				}

				return ErrBoom
			})
		}).
		Add("TABLE", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: toInt(rows)}, nil
		}).
		Add("TABLE_ROWS", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: toInt(rows), AcquireRows: true}, nil
		}).
		Add("TABLE_EOF", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: toInt(rows), ReleaseAtEOF: true}, nil
		}).
		Add("LENT", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Lent{W: w, Rows: toInt(rows)}, nil
		}).
		Add("SELF", func(ctx context.Context, rows runtime.Value) (runtime.Value, error) {
			h, err := sdkx.Acquire(ctx, w.Open("self"))
			if err != nil {
				return runtime.None, err
			}

			return &SelfCursor{Conn: Conn{H: h}, Rows: toInt(rows)}, nil
		}).
		Add("SNAPSHOT", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			h, err := sdkx.Acquire(ctx, w.Open(name.String()))
			if err != nil {
				return runtime.None, err
			}

			return &Snapshot{Conn: Conn{H: h}, W: w}, nil
		}).
		Add("TOPIC", func(_ context.Context, messages runtime.Value) (runtime.Value, error) {
			return &Topic{W: w, Messages: toInt(messages)}, nil
		}).
		Add("TOPIC_PAYLOADS", func(_ context.Context, messages runtime.Value) (runtime.Value, error) {
			return &Topic{W: w, Messages: toInt(messages), Payloads: true}, nil
		})

	fns.A2().
		Add("TABLE_FAIL", func(_ context.Context, rows, failAt runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: toInt(rows), FailAt: toInt(failAt)}, nil
		})

	fns.Var().
		Add("EXT_LIST", func(_ context.Context, values ...runtime.Value) (runtime.Value, error) {
			return NewExtList(w, values...), nil
		})
}

func (w *World) registerConsumers(fns runtime.FunctionDefs) {
	fns.A1().
		Add("USE", func(_ context.Context, v runtime.Value) (runtime.Value, error) {
			h, err := handleOf(v)
			if err != nil {
				return runtime.None, err
			}

			if err := h.Use(); err != nil {
				return runtime.None, err
			}

			return runtime.NewString(h.Name), nil
		}).
		Add("XCLONE", func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			c, ok := v.(runtime.Cloneable)
			if !ok {
				return runtime.None, runtime.TypeErrorOf(v, runtime.TypeCloneable)
			}

			return c.Clone(ctx)
		}).
		Add("COUNT_SCOPED", func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			n, err := CountScoped(ctx, v, 0)

			return runtime.NewInt(n), err
		}).
		Add("FIRST_SCOPED", func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			// Early exit: the traversal stops after one row.
			n, err := CountScoped(ctx, v, 1)

			return runtime.NewInt(n), err
		})

	fns.A2().
		Add("LOOKUP", func(ctx context.Context, v, key runtime.Value) (runtime.Value, error) {
			l, ok := v.(runtime.KeyLookup)
			if !ok {
				return runtime.None, errors.New("not a KeyLookup")
			}

			value, found, err := l.Lookup(ctx, key)
			if err != nil {
				return runtime.None, err
			}

			return runtime.NewArrayWith(value, runtime.NewBoolean(found)), nil
		}).
		Add("LOOKUP_AT", func(ctx context.Context, v, idx runtime.Value) (runtime.Value, error) {
			l, ok := v.(runtime.IndexLookup)
			if !ok {
				return runtime.None, errors.New("not an IndexLookup")
			}

			value, found, err := l.LookupAt(ctx, runtime.NewInt(toInt(idx)))
			if err != nil {
				return runtime.None, err
			}

			return runtime.NewArrayWith(value, runtime.NewBoolean(found)), nil
		}).
		Add("XPUSH", func(ctx context.Context, v, value runtime.Value) (runtime.Value, error) {
			a, ok := v.(runtime.Appendable)
			if !ok {
				return runtime.None, errors.New("not Appendable")
			}

			return runtime.True, a.Append(ctx, value)
		})

	fns.A3().
		Add("XPUT", func(ctx context.Context, v, key, value runtime.Value) (runtime.Value, error) {
			kw, ok := v.(runtime.KeyWritable)
			if !ok {
				return runtime.None, errors.New("not KeyWritable")
			}

			return runtime.True, kw.Set(ctx, key, value)
		})
}

func (w *World) registerControl(fns runtime.FunctionDefs) {
	fns.A0().
		Add("FAIL", func(context.Context) (runtime.Value, error) {
			return runtime.None, ErrBoom
		}).
		Add("PANIC", func(context.Context) (runtime.Value, error) {
			panic("native panic")
		})

	fns.A1().
		Add("PROBE", func(_ context.Context, v runtime.Value) (runtime.Value, error) {
			return v, nil
		}).
		Add("HOLD", func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			// A module that keeps the context it was called with.
			w.Retain(ctx)

			return v, nil
		})

	fns.A2().
		Add("HOOK", func(ctx context.Context, name, arg runtime.Value) (runtime.Value, error) {
			hook := w.hook(name.String())
			if hook == nil {
				return runtime.None, errors.New("no hook " + name.String())
			}

			return hook(ctx, arg)
		}).
		Add("OPEN_HELD", func(_ context.Context, index, name runtime.Value) (runtime.Value, error) {
			// Acquire through a context saved by an earlier callback.
			h, err := sdkx.Acquire(w.Retained(toInt(index)), w.Open(name.String()))
			if err != nil {
				return runtime.None, err
			}

			return &Conn{H: h}, nil
		})
}

// CountScoped is a consumer written the way an SDK helper would be: the
// cursor is opened under an operation scope and rows are read with the
// caller's context, so rows may be published while the cursor stays private.
// A positive limit stops early.
func CountScoped(ctx context.Context, v runtime.Value, limit int) (n int, err error) {
	iterable, ok := v.(runtime.Iterable)
	if !ok {
		return 0, runtime.TypeErrorOf(v, runtime.TypeIterable)
	}

	sctx, scope := sdkx.OpenScope(ctx)

	defer func() {
		if endErr := scope.End(); endErr != nil {
			err = errors.Join(err, endErr)
		}
	}()

	iter, err := iterable.Iterate(sctx)
	if err != nil {
		return 0, err
	}

	for limit <= 0 || n < limit {
		if _, _, err := iter.Next(ctx); err != nil {
			if errors.Is(err, io.EOF) {
				return n, nil
			}

			return n, err
		}

		n++
	}

	return n, nil
}

func handleOf(v runtime.Value) (*Handle, error) {
	switch c := v.(type) {
	case *Conn:
		return c.H, nil
	case *SelfCursor:
		return c.H, nil
	case *Snapshot:
		return c.H, nil
	case *Doc:
		return c.Backing, nil
	case *ExtList:
		if c.Dest == nil {
			return nil, errors.New("list has no external destination")
		}

		return c.Dest, nil
	default:
		return nil, runtime.TypeErrorOf(v, runtime.TypeObject)
	}
}

func toInt(v runtime.Value) int {
	switch n := v.(type) {
	case runtime.Int:
		return int(n)
	case runtime.Float:
		return int(n)
	default:
		return 0
	}
}
