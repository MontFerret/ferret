//go:build ownx1_explicit

package scope

import (
	"context"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type nothing struct{}

func (nothing) Close() error { return nil }

// A resource a module holds is already an allocated object, so the closer
// handed to the scope costs nothing more.
var closer io.Closer = nothing{}

// mustOwn prepares fixtures. It is not called while the timer runs.
func mustOwn(b *testing.B, scope *runtime.Scope) runtime.Lease {
	b.Helper()

	lease, err := scope.Own(closer)
	if err != nil {
		b.Fatal(err)
	}

	return lease
}

func BenchmarkScope(b *testing.B) {
	// A run that registers nothing: what every resource-free execution pays
	// to have a scope and to settle it.
	b.Run("Empty", func(b *testing.B) {
		for b.Loop() {
			var scope runtime.Scope

			if err := scope.Close(); err != nil {
				b.Fatal(err)
			}
		}
	})

	// One registration found through the context, released early: the shape
	// of the contemporary revision's AdoptSettle.
	b.Run("OwnRelease", func(b *testing.B) {
		var scope runtime.Scope

		ctx := runtime.WithScope(context.Background(), &scope)

		for b.Loop() {
			lease, err := runtime.Own(ctx, closer)
			if err != nil {
				b.Fatal(err)
			}

			if err := lease.Release(); err != nil {
				b.Fatal(err)
			}
		}
	})

	// Eight live at a time, all released early: the shape of FixedPeak8.
	b.Run("FixedPeak8", func(b *testing.B) {
		var (
			scope runtime.Scope
			live  [8]runtime.Lease
		)

		for b.Loop() {
			for i := range live {
				lease, err := scope.Own(closer)
				if err != nil {
					b.Fatal(err)
				}

				live[i] = lease
			}

			for _, lease := range live {
				if err := lease.Release(); err != nil {
					b.Fatal(err)
				}
			}
		}
	})

	for _, operation := range []string{"Own", "Release", "Close1", "Close32"} {
		b.Run(operation, func(b *testing.B) { benchmarkPrepared(b, operation) })
	}
}

// Independent scopes are prepared in batches so that the timer covers only
// the named transition, as the contemporary revision's benchmark does. Close1
// and Close32 report one settlement of a scope holding 1 and 32 resources.
func benchmarkPrepared(b *testing.B, operation string) {
	type fixture struct {
		scope runtime.Scope
		lease runtime.Lease
	}

	const batch = 128

	b.StopTimer()

	for completed := 0; completed < b.N; {
		fixtures := make([]fixture, min(batch, b.N-completed))

		for i := range fixtures {
			f := &fixtures[i]

			switch operation {
			case "Release", "Close1":
				f.lease = mustOwn(b, &f.scope)
			case "Close32":
				for range 32 {
					f.lease = mustOwn(b, &f.scope)
				}
			}
		}

		b.StartTimer()

		for i := range fixtures {
			f := &fixtures[i]

			var err error

			switch operation {
			case "Own":
				f.lease, err = f.scope.Own(closer)
			case "Release":
				err = f.lease.Release()
			default:
				err = f.scope.Close()
			}

			if err != nil {
				b.Fatal(err)
			}
		}

		b.StopTimer()

		completed += len(fixtures)
	}
}
