package vm

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

type (
	membershipSource struct {
		runtime.Value
		helper  *traversalSource
		openErr error
		reads   int
		closes  int
	}

	declaredMembershipSource  struct{ *membershipSource }
	delegatedMembershipSource struct{ *membershipSource }
	membershipList            struct {
		*runtime.Array
		source *membershipSource
	}
)

func (s *membershipSource) Copy() runtime.Value { return s }

func (s *membershipSource) Iterate(context.Context) (runtime.Iterator, error) {
	return s, nil
}

func (s *declaredMembershipSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.BorrowedCursor(s), nil
}

func (s *membershipSource) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	if s.reads != 0 {
		return nil, nil, io.EOF
	}

	s.reads++
	cursor, err := runtime.OpenScopedCursor(ctx, ctx, s.helper)
	s.openErr = err
	if err == nil {
		defer cursor.Close()
		if err := cursor.Publish(); err != nil {
			return nil, nil, err
		}
	}

	return runtime.Int(10), runtime.Int(0), nil
}

func (s *delegatedMembershipSource) Contains(ctx context.Context, _ runtime.Value) (runtime.Boolean, error) {
	_, _, err := s.Next(ctx)

	return runtime.True, err
}

func (l *membershipList) Iterate(context.Context) (runtime.Iterator, error) {
	return l.source, nil
}

func (s *membershipSource) Close() error {
	s.closes++

	return nil
}

// Includes must lend Next the request without the registered function's
// capability. A nested publication would take the only slot before keepx.
func TestManagedTraversalMembershipAuthority(t *testing.T) {
	for _, kind := range []string{"borrowed", "undeclared", "delegated"} {
		t.Run(kind, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				const query = "LET seen = collections::includes(@src, 10) RETURN [seen, keepx()]"
				helper := &traversalSource{Value: runtime.String("helper"), trace: &strings.Builder{}}
				src := &membershipSource{Value: runtime.String("loan"), helper: helper}
				var input runtime.Value = src
				wantCloses := 1
				switch kind {
				case "borrowed":
					input = &declaredMembershipSource{src}
					wantCloses = 0
				case "delegated":
					input = &delegatedMembershipSource{src}
					wantCloses = 0
				}

				starts, releases := 0, 0
				keep := WithFunction("keepx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
					return sdk.Acquire(ctx, func(context.Context) (runtime.Int, func() error, error) {
						starts++
						return 7, func() error {
							releases++

							return nil
						}, nil
					})
				})
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy))
				out, err := m.Run(t.Context(), mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", input), keep))
				requireManaged(t, m.Close())
				if src.reads != 1 || src.closes != wantCloses || !errors.Is(src.openErr, runtime.ErrOwnershipUnavailable) ||
					helper.starts != 0 || starts != 1 || releases != 0 {
					t.Fatalf("reads=%d closes=%d admission=%v helper=%d keep=%d/%d run=%v",
						src.reads, src.closes, src.openErr, helper.starts, starts, releases, err)
				}

				requireManaged(t, err)
				rows := out.Root().(runtime.List)
				seen, err := rows.At(t.Context(), 0)
				requireManaged(t, err)
				kept, err := rows.At(t.Context(), 1)
				requireManaged(t, err)
				requireManaged(t, out.Close())
				if seen != runtime.True || kept != runtime.Int(7) || releases != 1 {
					t.Fatalf("seen=%v kept=%v releases=%d", seen, kept, releases)
				}
			})
		})
	}
}

// Several implicit consumers read the iterator directly after opening it.
// Check that they don't reintroduce the registered call context at Next.
func TestManagedTraversalImplicitConsumers(t *testing.T) {
	decode := WithFunction("decodex", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
		var rows []int
		err := sdk.Decode(ctx, args[0], &rows)

		return runtime.True, err
	})
	for _, fn := range []string{"collections::count_distinct", "to_array", "to_object", "to_int", "to_float", "decodex"} {
		t.Run(fn, func(t *testing.T) {
			helper := &traversalSource{Value: runtime.String("helper"), trace: &strings.Builder{}}
			src := &membershipSource{Value: runtime.String("loan"), helper: helper}
			var input runtime.Value = &declaredMembershipSource{src}
			if fn == "to_int" || fn == "to_float" {
				input = &membershipList{Array: runtime.NewArray(0), source: src}
			}

			m := mustNewVM(t, mustCompileAt(t, compiler.Full, "RETURN "+fn+"(@src)"), WithResourceLimit(1))
			out, err := m.Run(t.Context(), mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", input), decode))
			requireManaged(t, err)
			requireManaged(t, out.Close())
			requireManaged(t, m.Close())
			if src.reads != 1 || !errors.Is(src.openErr, runtime.ErrOwnershipUnavailable) || helper.starts != 0 {
				t.Fatalf("reads=%d admission=%v helper=%d", src.reads, src.openErr, helper.starts)
			}
		})
	}
}
