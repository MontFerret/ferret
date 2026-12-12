// Package harness runs FQL against instrumented fake resources, through
// Ferret's public engine API and through the low-level VM API.
package harness

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/fake"
)

type (
	// World is one experiment's host side: a ledger and the host functions that
	// open, use, forward and close fake resources.
	World struct {
		Ledger *fake.Ledger

		// Shared is a resource owned by the host for the whole lifetime of the
		// world. Host functions hand it out but never own it.
		Shared *fake.Resource

		// Retained holds values that native Go code kept past the call that
		// received them, modelling a module that caches a handle.
		Retained []runtime.Value

		background sync.WaitGroup
	}
)

// HostPrefix marks resources owned by the embedding host, not by a run. A run
// that closes one of them closed something it had only borrowed.
const HostPrefix = "host:"

var (
	// ErrBoom is the error returned by the BOOM host function.
	ErrBoom = errors.New("harness: boom")

	// ErrCloseFailed is the error returned by resources opened with OPEN_FAILC.
	ErrCloseFailed = errors.New("harness: close failed")
)

// NewWorld creates a world with one host-owned shared resource.
func NewWorld() *World {
	ledger := fake.NewLedger(HostPrefix)

	return &World{
		Ledger: ledger,
		Shared: ledger.Open(HostPrefix + "shared"),
	}
}

// Wait blocks until background goroutines started by host functions finish.
func (w *World) Wait() {
	w.background.Wait()
}

// Register installs the experiment's host functions.
//
// Functions that open a resource call acquired, which is a no-op in the
// default build and registers the resource with the execution scope when the
// experiments are built with the ownx1_explicit tag against a patched Ferret.
func (w *World) Register(fns runtime.FunctionDefs) {
	w.registerOpeners(fns)
	w.registerUsers(fns)
	w.registerContainers(fns)
	w.registerControl(fns)
}

func (w *World) open(ctx context.Context, name runtime.Value, opts ...fake.Option) *fake.Resource {
	res := w.Ledger.Open(name.String(), opts...)
	acquired(ctx, res)

	return res
}

func (w *World) registerOpeners(fns runtime.FunctionDefs) {
	fns.A1().
		Add("OPEN", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			return w.open(ctx, name), nil
		}).
		Add("OPEN_PLAIN", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			res := w.Ledger.OpenPlain(name.String())
			acquired(ctx, res)

			return res, nil
		}).
		Add("OPEN_WRAPPED", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			return &fake.Wrapped{Inner: w.open(ctx, name)}, nil
		}).
		Add("OPEN_OBJ", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			return runtime.NewObjectWith(map[string]runtime.Value{
				"name": runtime.NewString(name.String()),
				"conn": w.open(ctx, name),
			}), nil
		}).
		Add("OPEN_FAILC", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			return w.open(ctx, name, fake.WithCloseError(fmt.Errorf("%s: %w", name.String(), ErrCloseFailed))), nil
		}).
		Add("OPEN_PANICC", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			return w.open(ctx, name, fake.WithClosePanic()), nil
		}).
		Add("OPEN_THEN_FAIL", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			// A native function that acquires and then fails without cleaning
			// up after itself, returning both a value and an error.
			return w.open(ctx, name), ErrBoom
		})

	fns.A0().
		Add("SHARED", func(context.Context) (runtime.Value, error) {
			// Borrowed: the host owns it, so no acquisition is reported.
			return w.Shared, nil
		})

	fns.A2().
		Add("OPEN_MANY", func(ctx context.Context, prefix, count runtime.Value) (runtime.Value, error) {
			n, _ := count.(runtime.Int)
			out := runtime.NewArray(int(n))

			for i := 0; i < int(n); i++ {
				res := w.open(ctx, runtime.NewString(fmt.Sprintf("%s%d", prefix.String(), i)))

				if err := out.Append(ctx, res); err != nil {
					return runtime.None, err
				}
			}

			return out, nil
		}).
		Add("OPEN_SLOW", func(ctx context.Context, name, ms runtime.Value) (runtime.Value, error) {
			delay, _ := ms.(runtime.Int)

			return w.open(ctx, name, fake.WithCloseDelay(time.Duration(delay)*time.Millisecond)), nil
		}).
		Add("CHILD", func(ctx context.Context, parent, name runtime.Value) (runtime.Value, error) {
			p, ok := parent.(*fake.Resource)
			if !ok {
				return runtime.None, fmt.Errorf("CHILD: unexpected %T", parent)
			}

			return w.open(ctx, name, fake.WithParent(p)), nil
		}).
		Add("LATE_OPEN", func(ctx context.Context, name, ms runtime.Value) (runtime.Value, error) {
			// A module goroutine that acquires after the call returned.
			delay, _ := ms.(runtime.Int)

			w.background.Add(1)

			go func() {
				defer w.background.Done()

				time.Sleep(time.Duration(delay) * time.Millisecond)
				lateAcquired(ctx, w.Ledger.Open(name.String()))
			}()

			return runtime.True, nil
		})
}

func (w *World) registerUsers(fns runtime.FunctionDefs) {
	fns.A1().
		Add("USE", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			return Use(arg)
		}).
		Add("IDENT", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			return arg, nil
		}).
		Add("CLOSE", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			res, ok := arg.(*fake.Resource)
			if !ok {
				return runtime.None, fmt.Errorf("CLOSE: unexpected %T", arg)
			}

			return runtime.None, res.Close()
		}).
		Add("RELEASE", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			res, ok := arg.(*fake.Resource)
			if !ok {
				return runtime.None, fmt.Errorf("RELEASE: unexpected %T", arg)
			}

			return runtime.None, res.Release()
		}).
		Add("STASH", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			w.Retained = append(w.Retained, arg)

			return runtime.True, nil
		}).
		Add("KEEP", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			// A module moves the resource out of the run, to an owner that
			// outlives it. It reports whether the runtime let go of it.
			res, ok := arg.(*fake.Resource)
			if !ok {
				return runtime.None, fmt.Errorf("KEEP: unexpected %T", arg)
			}

			kept := res.Forget()
			w.Retained = append(w.Retained, arg)

			return runtime.NewBoolean(kept), nil
		}).
		Add("LAZY", func(ctx context.Context, name runtime.Value) (runtime.Value, error) {
			// The value keeps the context of the call that created it and
			// registers what it acquires later with that execution.
			return w.Ledger.NewLazy(name.String(), func(res *fake.Resource) {
				lateAcquired(ctx, res)
			}), nil
		})

	fns.A2().
		Add("LAZY_LIST", func(_ context.Context, name, size runtime.Value) (runtime.Value, error) {
			// Each element is acquired while the list is read, and registered
			// with the context that the reader passes in.
			n, _ := size.(runtime.Int)

			return w.Ledger.NewLazyList(name.String(), int(n), func(ctx context.Context, res *fake.Resource) {
				lateAcquired(ctx, res)
			}), nil
		}).
		Add("LATE_USE", func(_ context.Context, arg, ms runtime.Value) (runtime.Value, error) {
			// A module goroutine that keeps using a handle after the run.
			res, ok := arg.(*fake.Resource)
			if !ok {
				return runtime.None, fmt.Errorf("LATE_USE: unexpected %T", arg)
			}

			delay, _ := ms.(runtime.Int)

			w.background.Add(1)

			go func() {
				defer w.background.Done()

				time.Sleep(time.Duration(delay) * time.Millisecond)
				_ = res.Use()
			}()

			return runtime.True, nil
		}).
		Add("NEST", func(_ context.Context, query, arg runtime.Value) (runtime.Value, error) {
			// A host function that runs a nested query and passes a value of
			// the outer execution into it as a parameter.
			out := w.runEngine(Request{Query: query.String(), Params: map[string]runtime.Value{"r": arg}})
			if out.Err != nil {
				return runtime.None, out.Err
			}

			return runtime.NewString(out.Output), nil
		})
}

func (w *World) registerContainers(fns runtime.FunctionDefs) {
	fns.A0().
		Add("BOX", func(context.Context) (runtime.Value, error) {
			return w.Ledger.NewBox(), nil
		})

	fns.A1().
		Add("BOX_LAST", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			box, ok := arg.(*fake.Box)
			if !ok || len(box.Items) == 0 {
				return runtime.None, fmt.Errorf("BOX_LAST: unexpected %T", arg)
			}

			return box.Items[len(box.Items)-1], nil
		})

	fns.A2().
		Add("BOX_PUT", func(_ context.Context, arg, value runtime.Value) (runtime.Value, error) {
			box, ok := arg.(*fake.Box)
			if !ok {
				return runtime.None, fmt.Errorf("BOX_PUT: unexpected %T", arg)
			}

			box.Items = append(box.Items, value)

			return runtime.NewInt(len(box.Items)), nil
		}).
		Add("CURSOR", func(_ context.Context, name, size runtime.Value) (runtime.Value, error) {
			n, _ := size.(runtime.Int)

			return w.Ledger.NewCursor(name.String(), int(n), 0), nil
		}).
		Add("EMITTER", func(_ context.Context, name, events runtime.Value) (runtime.Value, error) {
			n, _ := events.(runtime.Int)

			return w.Ledger.NewEmitter(name.String(), int(n)), nil
		})

	fns.A3().
		Add("CURSOR_FAIL", func(_ context.Context, name, size, failAt runtime.Value) (runtime.Value, error) {
			n, _ := size.(runtime.Int)
			at, _ := failAt.(runtime.Int)

			return w.Ledger.NewCursor(name.String(), int(n), int(at)), nil
		})
}

func (w *World) registerControl(fns runtime.FunctionDefs) {
	fns.A0().
		Add("UNENCODABLE", func(context.Context) (runtime.Value, error) {
			return fake.Unencodable{}, nil
		}).
		Add("PANIC_ON_ENCODE", func(context.Context) (runtime.Value, error) {
			return fake.PanicOnEncode{}, nil
		}).
		Add("BOOM", func(context.Context) (runtime.Value, error) {
			return runtime.None, ErrBoom
		}).
		Add("PANIC", func(context.Context) (runtime.Value, error) {
			panic("harness: host function panic")
		}).
		Add("OPEN_COUNT", func(context.Context) (runtime.Value, error) {
			// Host-owned resources are not part of the count.
			return runtime.NewInt(w.Ledger.OpenCount()), nil
		})

	fns.A1().
		Add("SLEEP_HARD", func(ctx context.Context, ms runtime.Value) (runtime.Value, error) {
			// A native call that does not observe cancellation.
			time.Sleep(time.Duration(runtime.ToIntSafe(ctx, ms)) * time.Millisecond)

			return runtime.None, nil
		}).
		Add("SLEEP", func(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
			ms, _ := arg.(runtime.Int)

			select {
			case <-ctx.Done():
				return runtime.None, ctx.Err()
			case <-time.After(time.Duration(ms) * time.Millisecond):
				return runtime.True, nil
			}
		})
}

// Use performs one operation on a fake resource value and returns its name.
func Use(arg runtime.Value) (runtime.Value, error) {
	switch v := arg.(type) {
	case *fake.Resource:
		if err := v.Use(); err != nil {
			return runtime.None, err
		}

		return runtime.NewString(v.Name()), nil
	case *fake.Wrapped:
		if err := v.Inner.Use(); err != nil {
			return runtime.None, err
		}

		return runtime.NewString(v.Inner.Name()), nil
	default:
		return runtime.None, fmt.Errorf("USE: unexpected %T", arg)
	}
}
