package uapi

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/api"

	"github.com/MontFerret/ferret/v2/pkg/engine"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type reporterResource struct {
	runtime.Value
	closeErr error
	closes   *int
}

func (r *reporterResource) ResourceID() uint64 { return 1 }

func (r *reporterResource) Close() error {
	*r.closes++

	return r.closeErr
}

// The Universal adapter passes the native cleanup reporter through. A work
// panic that leaves a portable run still releases the result it produced, and
// the release failure the panic cannot carry reaches the configured reporter
// once.
func TestRuntimeForwardsCleanupErrorReporter(t *testing.T) {
	payload, releaseErr := errors.New("after-run hook panicked"), errors.New("release failed")

	var (
		reported []error
		closes   int
	)

	portable, err := New("test-core-version",
		engine.WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
		engine.WithFunctionsRegistrar(func(ns runtime.Namespace) {
			ns.Function().A0().Add("OPEN", func(runtime.CallContext) (runtime.Value, error) {
				return &reporterResource{Value: runtime.String("open"), closeErr: releaseErr, closes: &closes}, nil
			})
		}),
		engine.WithAfterRunHook(func(context.Context, error) error { panic(payload) }),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = portable.Close() })

	recovered := func() (recovered any) {
		defer func() { recovered = recover() }()

		_, _ = portable.Run(t.Context(), api.NewAnonymousSource("RETURN OPEN()"))

		return nil
	}()
	if recovered != payload {
		t.Fatalf("recovered %v, want the hook's payload", recovered)
	}

	if closes != 1 || len(reported) != 1 || !errors.Is(reported[0], releaseErr) {
		t.Fatalf("closes=%d reported=%v, want one release and its failure reported once", closes, reported)
	}
}
