// Package destinations_test checks a transitive factory behind a stdlib call.
// The owner starts full. Any successful result needs an identified closer.
package destinations_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

type (
	source struct {
		*runtime.Array
		opens int
	}
	declared    struct{ *source }
	destination struct {
		*runtime.Array
		closes int
	}
)

func (s *source) New(context.Context) (runtime.List, error) {
	s.opens++

	return &destination{Array: runtime.NewArray(0)}, nil
}

func (s *declared) Destination(context.Context) (runtime.DestinationGrant[runtime.List], error) {
	return runtime.ManagedDestination(s.New), nil
}

func (d *destination) Close() error {
	d.closes++

	return nil
}

func TestReverseAtCapacity(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		declares, direct, refused bool
	}{
		{"issued_declared", true, false, true},
		{"issued_undeclared", false, false, false},
		{"direct_declared", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, err := ownership.NewExecution(1)
			if err != nil {
				t.Fatal(err)
			}
			defer owner.Drain()

			ctx := t.Context()
			s := &source{Array: runtime.NewArrayWith(runtime.Int(1), runtime.Int(2))}
			var input runtime.List = s
			if tc.declares {
				input = &declared{s}
			}

			// Hold the only slot throughout the call.
			p := owner.Permit()
			defer p.Revoke()
			if _, err := p.Reserve(); err != nil {
				t.Fatal(err)
			}
			out, err := invocation.Invoke(ctx, owner, func(call runtime.CallContext) (runtime.Value, error) {
				if tc.direct {
					call = runtime.NewDirectCallContext(call)
				}

				return collections.Reverse(call, input)
			})

			if tc.refused {
				if !errors.Is(err, runtime.ErrAcquisitionLimit) || s.opens != 0 {
					t.Fatalf("error=%v opens=%d", err, s.opens)
				}
				t.Logf("opens=%d error=%v", s.opens, err)

				return
			}

			d, ok := out.(*destination)
			if err != nil || !ok || s.opens != 1 {
				t.Fatalf("output=%T error=%v opens=%d", out, err, s.opens)
			}
			if err := owner.Drain(); err != nil || d.closes != 0 {
				t.Fatalf("drain=%v closes=%d", err, d.closes)
			}
			for i, want := range []runtime.Int{2, 1} {
				got, err := d.At(ctx, runtime.Int(i))
				if err != nil || got != want {
					t.Fatalf("index=%d got=%v error=%v", i, got, err)
				}
			}

			if err := d.Close(); err != nil || d.closes != 1 {
				t.Fatalf("caller close=%v closes=%d", err, d.closes)
			}
			t.Logf("opens=%d after drain=0 after caller close=%d", s.opens, d.closes)
		})
	}
}
