package sdk_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type (
	// decodeFaultSource is a keyed source whose traversal owes one release.
	// Declared, its cursor is fresh; undeclared, its iterator is closable and
	// released by the decoder under the alpha rule.
	decodeFaultSource struct {
		*runtime.Object
		readPanic    any
		releaseErr   error
		releasePanic any
		closes       int
	}

	declaredDecodeFaultSource struct{ *decodeFaultSource }

	decodeFaultCursor struct{ source *decodeFaultSource }
)

func (s *decodeFaultSource) Iterate(context.Context) (runtime.Iterator, error) {
	return &decodeFaultCursor{source: s}, nil
}

func (s declaredDecodeFaultSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		return &decodeFaultCursor{source: s.decodeFaultSource}, nil
	}), nil
}

func (c *decodeFaultCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if c.source.readPanic != nil {
		panic(c.source.readPanic)
	}

	return runtime.None, runtime.None, io.EOF
}

func (c *decodeFaultCursor) Close() error {
	c.source.closes++

	if c.source.releasePanic != nil {
		panic(c.source.releasePanic)
	}

	return c.source.releaseErr
}

func decodeTargets() map[string]func(ctx context.Context, src runtime.Value) error {
	return map[string]func(ctx context.Context, src runtime.Value) error{
		"slice": func(ctx context.Context, src runtime.Value) error {
			var dst []int

			return sdk.Decode(ctx, src, &dst)
		},
		"array": func(ctx context.Context, src runtime.Value) error {
			var dst [1]int

			return sdk.Decode(ctx, src, &dst)
		},
		"map": func(ctx context.Context, src runtime.Value) error {
			var dst map[string]int

			return sdk.Decode(ctx, src, &dst)
		},
	}
}

func decodeSources(source *decodeFaultSource) map[string]runtime.Value {
	return map[string]runtime.Value{
		"declared":   declaredDecodeFaultSource{source},
		"undeclared": source,
	}
}

// A decode traversal that panics cannot return its release failure. The
// failure follows the panic to the execution boundary the decode context
// belongs to, or to the fallback when the decode is standalone. The panic
// keeps its payload and the cursor is released exactly once.
func TestDecodePanicRoutesReleaseFailure(t *testing.T) {
	for target, decode := range decodeTargets() {
		for declaration := range decodeSources(nil) {
			for _, scoped := range []bool{false, true} {
				name := target + "/" + declaration + "/" + map[bool]string{false: "standalone", true: "scoped"}[scoped]
				t.Run(name, func(t *testing.T) {
					payload, releaseErr := errors.New("read panicked"), errors.New("release failed")
					source := &decodeFaultSource{Object: runtime.NewObject(), readPanic: payload, releaseErr: releaseErr}

					var fallback []error

					t.Cleanup(cleanup.SetFallback(func(err error) { fallback = append(fallback, err) }))

					scope := cleanup.NewScope(nil)
					ctx := t.Context()

					if scoped {
						ctx = cleanup.WithScope(ctx, scope)
					}

					recovered := func() (recovered any) {
						defer func() { recovered = recover() }()

						_ = decode(ctx, decodeSources(source)[declaration])

						return nil
					}()
					if recovered != payload {
						t.Fatalf("recovered %v, want the read payload", recovered)
					}

					if source.closes != 1 {
						t.Fatalf("cursor released %d times, want one", source.closes)
					}

					routed := scope.Seal()

					if scoped {
						if !errors.Is(routed, releaseErr) || len(fallback) != 0 {
							t.Fatalf("scope received %v, fallback %v", routed, fallback)
						}

						return
					}

					if routed != nil || len(fallback) != 1 || !errors.Is(fallback[0], releaseErr) {
						t.Fatalf("scope received %v, fallback %v", routed, fallback)
					}
				})
			}
		}
	}
}

// A release that fails after the traversal returned is joined into the
// decoder's error, as a structured cleanup error when the release panicked,
// and is delivered nowhere else.
func TestDecodeReturnsReleaseFailureWithoutReportingIt(t *testing.T) {
	for target, decode := range decodeTargets() {
		for declaration := range decodeSources(nil) {
			for _, releasePanics := range []bool{false, true} {
				name := target + "/" + declaration + "/" + map[bool]string{false: "error", true: "panic"}[releasePanics]
				t.Run(name, func(t *testing.T) {
					releaseErr := errors.New("release failed")
					source := &decodeFaultSource{Object: runtime.NewObject()}

					if releasePanics {
						source.releasePanic = releaseErr
					} else {
						source.releaseErr = releaseErr
					}

					var fallback []error

					t.Cleanup(cleanup.SetFallback(func(err error) { fallback = append(fallback, err) }))

					scope := cleanup.NewScope(nil)

					var err error

					recovered := func() (recovered any) {
						defer func() { recovered = recover() }()

						err = decode(cleanup.WithScope(t.Context(), scope), decodeSources(source)[declaration])

						return nil
					}()
					if recovered != nil {
						t.Fatalf("release panic escaped the decoder: %v", recovered)
					}

					var cleanupPanic *runtime.CleanupPanic
					if !errors.Is(err, releaseErr) || errors.As(err, &cleanupPanic) != releasePanics || source.closes != 1 {
						t.Fatalf("decode = %v after %d releases", err, source.closes)
					}

					if routed := scope.Seal(); routed != nil || len(fallback) != 0 {
						t.Fatalf("returned failure was also routed: scope %v fallback %v", routed, fallback)
					}
				})
			}
		}
	}
}
