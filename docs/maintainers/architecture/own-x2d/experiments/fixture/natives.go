//go:build ownx2d_managed

package fixture

import (
	"context"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// Register installs the host functions. Every one of them has a released
// alpha.64 signature and ordinary registration.
func (w *World) Register(fns runtime.FunctionDefs) {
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
		}).
		Add("STORE_FAIL", func(context.Context) (runtime.Value, error) {
			return &Store{W: w, FailSets: true}, nil
		}).
		Add("SELF", func(context.Context) (runtime.Value, error) {
			return &SelfCursor{H: w.App, Rows: 3}, nil
		}).
		Add("FAIL", func(context.Context) (runtime.Value, error) {
			return runtime.None, ErrBoom
		}).
		Add("PANIC", func(context.Context) (runtime.Value, error) {
			panic(ErrBoom)
		})

	fns.A1().
		Add("OPEN", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			// A published resource-producing function.
			h, err := sdk.Acquire(ctx, w.Open(name.String()))
			if err != nil {
				return runtime.None, err
			}

			return &Conn{H: h}, nil
		}).
		Add("OPEN_THEN_FAIL", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			// The duty is published before the callback fails.
			if _, err := sdk.Acquire(ctx, w.Open(name.String())); err != nil {
				return runtime.None, err
			}

			return runtime.None, ErrBoom
		}).
		Add("OPEN_PRIVATE_THEN_FAIL", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			return runtime.None, sdk.Scope(ctx, func(ctx context.Context) error {
				if _, err := sdk.Acquire(ctx, w.Open(name.String())); err != nil {
					return err
				}

				return ErrBoom
			})
		}).
		Add("TABLE", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: intOf(rows)}, nil
		}).
		Add("TABLE_BAD_RELEASE", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: intOf(rows), FailRelease: true}, nil
		}).
		Add("EXT_MAP", func(_ context.Context, n runtime.Value) (runtime.Value, error) {
			return w.extMap(intOf(n), 0), nil
		}).
		Add("TABLE_LAZY", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: intOf(rows), Lazy: true}, nil
		}).
		Add("TABLE_ROWS", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: intOf(rows), AcquireRows: true}, nil
		}).
		Add("TABLE_CLOSER", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: intOf(rows), Closer: true}, nil
		}).
		Add("LENT", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			return &Lent{W: w, Rows: intOf(rows)}, nil
		}).
		Add("EXT_LIST", func(ctx context.Context, n runtime.Value) (runtime.Value, error) {
			return w.extList(ctx, intOf(n), &ExtList{W: w})
		}).
		Add("EXT_LIST_CLOSER", func(ctx context.Context, n runtime.Value) (runtime.Value, error) {
			return w.extList(ctx, intOf(n), &ExtList{W: w, Closer: true})
		}).
		Add("LEASE", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			// An independent lease: the module keeps the duty's handle so
			// that the program can give the resource back early.
			h, grant, err := sdk.AcquireGrant(ctx, w.Open(name.String()))
			if err != nil {
				return runtime.None, err
			}

			return &Lease{Conn: Conn{H: h}, Grant: grant}, nil
		}).
		Add("UNLEASE", func(_ context.Context, v runtime.Value) (runtime.Value, error) {
			lease, ok := v.(*Lease)
			if !ok {
				return runtime.None, fmt.Errorf("UNLEASE: not a lease: %T", v)
			}

			// Repeating the release is inert: the duty is settled once.
			return runtime.True, lease.Grant.Release()
		}).
		Add("USE", func(_ context.Context, v runtime.Value) (runtime.Value, error) {
			c, ok := v.(*Conn)
			if !ok {
				return runtime.None, fmt.Errorf("USE: not a connection: %T", v)
			}

			if err := c.H.Use(); err != nil {
				return runtime.None, err
			}

			return runtime.NewString(c.H.Name), nil
		}).
		Add("PROBE", func(_ context.Context, label runtime.Value) (runtime.Value, error) {
			w.Log("probe:%s", label.String())

			return label, nil
		}).
		Add("RETAIN", func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			w.Retain(ctx)

			return v, nil
		}).
		Add("DECODE_INTS", func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			// An SDK consumer path: decoding traverses the source.
			var out []int

			if err := sdk.Decode(ctx, v, &out); err != nil {
				return runtime.None, err
			}

			return runtime.NewInt(len(out)), nil
		})

	fns.A2().
		Add("TABLE_FAIL", func(_ context.Context, rows, at runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Rows: intOf(rows), FailAt: intOf(at)}, nil
		}).
		Add("TABLE_NAMED", func(_ context.Context, name, rows runtime.Value) (runtime.Value, error) {
			return &Table{W: w, Name: name.String(), Rows: intOf(rows)}, nil
		}).
		Add("EXT_LIST_FAIL", func(ctx context.Context, n, at runtime.Value) (runtime.Value, error) {
			return w.extList(ctx, intOf(n), &ExtList{W: w, FailAppendAt: intOf(at)})
		}).
		Add("EXT_LIST_CLOSER_FAIL", func(ctx context.Context, n, at runtime.Value) (runtime.Value, error) {
			return w.extList(ctx, intOf(n), &ExtList{W: w, Closer: true, FailAppendAt: intOf(at)})
		}).
		Add("EXT_MAP_FAIL", func(_ context.Context, n, at runtime.Value) (runtime.Value, error) {
			return w.extMap(intOf(n), intOf(at)), nil
		}).
		Add("EXT_LIST_PANIC", func(ctx context.Context, n, at runtime.Value) (runtime.Value, error) {
			return w.extList(ctx, intOf(n), &ExtList{W: w, PanicAppendAt: intOf(at)})
		}).
		Add("XPUT", func(ctx context.Context, store, key runtime.Value) (runtime.Value, error) {
			s, ok := store.(runtime.KeyWritable)
			if !ok {
				return runtime.None, fmt.Errorf("XPUT: not writable: %T", store)
			}

			return runtime.True, s.Set(ctx, key, runtime.None)
		}).
		Add("HOOK", func(ctx context.Context, name, arg runtime.Value) (runtime.Value, error) {
			hook := w.hook(name.String())
			if hook == nil {
				return runtime.None, fmt.Errorf("HOOK: %s is not installed", name)
			}

			return hook(ctx, arg)
		})
}

// extMap builds a source map of n entries that the application lends. Its
// factory builds backed destinations whose Set fails at failAt.
func (w *World) extMap(n, failAt int) runtime.Value {
	src := &ExtMap{Object: runtime.NewObject(), W: w, FailSetAt: failAt}

	for i := 1; i <= n; i++ {
		_ = src.Object.Set(context.Background(), runtime.NewString(fmt.Sprintf("k%d", i)), runtime.NewInt(i))
	}

	return src
}

// extList builds a source list of n integers that the application lends: it
// has no backing of its own, and its factory builds backed destinations.
func (w *World) extList(_ context.Context, n int, proto *ExtList) (runtime.Value, error) {
	proto.Array = runtime.NewArray(n)

	for i := 1; i <= n; i++ {
		if err := proto.Array.Append(context.Background(), runtime.NewInt(i)); err != nil {
			return runtime.None, err
		}
	}

	// The failure switches apply to destinations only.
	src := *proto
	src.FailAppendAt, src.PanicAppendAt = 0, 0
	dst := *proto
	src.Array = proto.Array

	return &sourceList{ExtList: &src, proto: &dst}, nil
}

// sourceList is the lent source: its New clones the prototype's settings.
type sourceList struct {
	*ExtList
	proto *ExtList
}

func (s *sourceList) New(ctx context.Context) (runtime.List, error) {
	return s.proto.New(ctx)
}

func (s *sourceList) Copy() runtime.Value { return s }

func intOf(v runtime.Value) int {
	if i, ok := v.(runtime.Int); ok {
		return int(i)
	}

	return 0
}
