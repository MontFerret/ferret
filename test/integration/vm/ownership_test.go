package vm_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	fileSink struct {
		runtime.Value
		held   runtime.Value
		writes int
	}

	fileLoan struct {
		runtime.Value
		file     *os.File
		attempts int
	}
)

func (s *fileSink) Set(_ context.Context, _ runtime.Value, v runtime.Value) error {
	s.held = v
	s.writes++

	return errors.New("write failed after retaining the file")
}

func (l *fileLoan) Close() error {
	l.attempts++

	return l.file.Close()
}

func TestManagedRetryHandoff(t *testing.T) {
	testFileHandoff(t, false)
}

func TestManagedCopiedRetryHandoff(t *testing.T) {
	testFileHandoff(t, true)
}

func testFileHandoff(t *testing.T, copied bool) {
	t.Helper()

	const query = "RETURN publishx(@sink, @direct, @wrapped) ON ERROR RETRY 1 OR RETURN 9"
	path := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(path, []byte("live"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		for _, mode := range []struct {
			name   string
			policy vm.PanicPolicy
		}{{"recover", vm.PanicRecover}, {"propagate", vm.PanicPropagate}} {
			t.Run(level.String()+"/"+mode.name, func(t *testing.T) {
				c := mustNewCompiler(t, compiler.WithOptimizationLevel(level))
				p, err := c.Compile(t.Context(), source.NewAnonymous(query))
				if err != nil || compiler.OptimizationLevel(p.Metadata.OptimizationLevel) != level {
					t.Fatalf("compile at %s: %v", level, err)
				}

				m, err := vm.NewWith(p, vm.WithResourceLimit(3), vm.WithPanicPolicy(mode.policy))
				if err != nil {
					t.Fatal(err)
				}
				defer m.Close()

				runFileHandoff(t, path, m, copied)
			})
		}
	}
}

func runFileHandoff(t *testing.T, path string, m *vm.VM, copied bool) {
	t.Helper()

	external, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer external.Close()
	loan := &fileLoan{Value: runtime.String("loan"), file: external}
	wrapped := sdk.NewHostValue(loan)
	sink := &fileSink{Value: runtime.String("sink")}
	var (
		first      *vm.Result
		saved      context.Context
		conversion context.Context
		views      [3]*sdk.HostValue[*os.File]
		releases   [3]int
		trace      string
	)
	read := func(f *os.File) {
		t.Helper()

		var buf [4]byte
		if _, err := f.ReadAt(buf[:], 0); err != nil || string(buf[:]) != "live" {
			t.Fatalf("file expired early: %q, %v", buf, err)
		}
	}

	starts := 0
	open := func(ctx context.Context) (*sdk.HostValue[*os.File], error) {
		return sdk.Acquire(ctx, func(context.Context) (*sdk.HostValue[*os.File], func() error, error) {
			index := starts
			starts++
			if index >= len(views) {
				t.Fatal("opened a fourth file")
			}
			f, err := os.Open(path)
			if err != nil {
				return nil, nil, err
			}

			return sdk.NewHostValue(f), func() error {
				releases[index]++
				trace += string("ABC"[index])
				if first == nil || first.Root() != runtime.None || first.Close() != nil {
					t.Error("release saw a live root or reentered disposal")
				}

				return f.Close()
			}, nil
		})
	}
	var expired, full int
	refused := func(ctx context.Context, want error) {
		t.Helper()

		before := starts
		v, err := open(ctx)
		if !errors.Is(err, want) || v != nil || starts != before {
			t.Fatalf("refusal = %v, opens = %d, want %v with no opens", err, starts-before, want)
		}

		if errors.Is(err, sdk.ErrExpiredAuthority) {
			expired++
		}

		if errors.Is(err, sdk.ErrResourceLimit) {
			full++
		}
	}

	var savedID uint64

	// In the copy case only the sink retains A. Resolve the stored element
	// again at every boundary, including after the first result is closed.
	stored := func() *sdk.HostValue[*os.File] {
		t.Helper()

		if !copied {
			if sink.held != views[0] {
				t.Fatal("setter lost the original view")
			}

			return views[0]
		}

		v, err := sink.held.(runtime.List).At(t.Context(), 0)
		if err != nil {
			t.Fatal(err)
		}

		alias := v.(*sdk.HostValue[*os.File])
		if alias.Hash() != savedID {
			t.Fatal("setter lost the copied view")
		}

		return alias
	}

	calls := 0
	publish := sdk.Bind3(func(ctx context.Context, dst *fileSink, direct *fileLoan, opaque *sdk.HostValue[*fileLoan]) (runtime.Int, error) {
		calls++
		if dst != sink || direct != loan || opaque != wrapped || opaque.Target() != loan {
			t.Fatal("changed host arguments")
		}
		read(direct.file)
		switch calls {
		case 1:
			saved = ctx
			view, err := open(ctx)
			if err != nil {
				t.Fatal(err)
			}

			if copied {
				savedID = view.Hash()
				alias := view.Copy().(*sdk.HostValue[*os.File])
				if alias == view || alias.Target() != view.Target() || alias.Hash() != savedID {
					t.Fatal("copy must preserve identity and backing in a distinct wrapper")
				}

				return 0, dst.Set(ctx, runtime.String("saved"), runtime.NewArrayWith(alias))
			}

			views[0] = view

			return 0, dst.Set(ctx, runtime.String("saved"), view)
		case 2:
			if dst.writes != 1 {
				t.Fatal("retry lost the published view")
			}
			read(stored().Target())
			view, err := open(ctx)
			views[1] = view

			return 7, err
		case 3:
			refused(saved, sdk.ErrExpiredAuthority)

			return 8, nil
		default:
			t.Fatal("unexpected extra attempt")

			return 0, nil
		}
	})
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{
		vm.WithFunctionsRegistrar(func(f runtime.FunctionDefs) { f.A3().Add("publishx", publish) }),
		vm.WithParam("sink", sink), vm.WithParam("direct", loan), vm.WithParam("wrapped", wrapped),
	})
	if err != nil {
		t.Fatal(err)
	}

	first, err = m.Run(t.Context(), env)
	if err != nil || first.Root() != runtime.Int(7) || calls != 2 || starts != 2 || sink.writes != 1 {
		t.Fatalf("run = %v, %v, calls=%d opens=%d writes=%d", first.Root(), err, calls, starts, sink.writes)
	}
	defer first.Close()
	read(stored().Target())
	refused(saved, sdk.ErrExpiredAuthority)
	second, err := m.Run(t.Context(), env)
	if err != nil || second.Root() != runtime.Int(8) || calls != 3 {
		t.Fatalf("reuse = %v, %v, calls=%d", second.Root(), err, calls)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}

	read(stored().Target())

	if err := m.Close(); err != nil {
		t.Fatal(err)
	}

	read(stored().Target())
	read(views[1].Target())
	failure := errors.New("conversion")
	result, err := vm.MaterializeContext(t.Context(), first, func(ctx context.Context, root runtime.Value) (int, error) {
		conversion = ctx
		refused(saved, sdk.ErrExpiredAuthority)
		view, err := open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		views[2] = view
		refused(ctx, sdk.ErrResourceLimit)
		if first.Close() != sdk.ErrResourceBusy || first.Root() != root || root != runtime.Int(7) {
			t.Fatal("busy close changed the result")
		}

		return 11, failure
	})
	if result != 0 || err != failure || trace != "" {
		t.Fatalf("conversion = %d, %v, trace = %q", result, err, trace)
	}
	refused(conversion, sdk.ErrExpiredAuthority)
	read(stored().Target())
	for _, view := range views[1:] {
		read(view.Target())
	}
	if _, err := vm.Materialize(first, func(runtime.Value) (vm.Materialized[int], error) {
		t.Fatal("second conversion")

		return vm.Materialized[int]{}, nil
	}); !errors.Is(err, runtime.ErrInvalidOperation) {
		t.Fatalf("repeat conversion: %v", err)
	}
	for range 2 {
		if err := first.Close(); err != nil || first.Root() != runtime.None || trace != "CBA" || releases != [3]int{1, 1, 1} {
			t.Fatalf("close = %v, trace=%q releases=%v", err, trace, releases)
		}
	}
	for _, view := range []*sdk.HostValue[*os.File]{stored(), views[1], views[2]} {
		if _, err := view.Target().ReadAt(make([]byte, 1), 0); !errors.Is(err, os.ErrClosed) {
			t.Fatalf("expected a closed backing, got %v", err)
		}
	}
	read(wrapped.Target().file)

	route := "unknown"
	if starts == 3 && trace == "CBA" && expired == 4 && full == 1 {
		route = "managed"
	}

	t.Logf("OWN.X3 %s published calls=%d writes=%d opens=%d expired=%d full=%d releases=%s loan-closes=%d",
		route, calls, sink.writes, starts, expired, full, trace, loan.attempts)

	if route != "managed" || loan.attempts != 0 || starts != 3 || sink.writes != 1 {
		t.Fatalf("loan closes=%d opens=%d writes=%d", loan.attempts, starts, sink.writes)
	}
}
