package vm

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	vmtest "github.com/MontFerret/ferret/v2/pkg/vm/test"
)

// Closing a VM releases what it still holds whatever an earlier release did.
// With the sequence panic, success, error, success every closer is attempted
// once in order, the panic is returned as a structured cleanup error ahead of
// the returned error, and closing again replays that outcome without a second
// attempt.
func TestVMCloseAttemptsEveryCloserAfterAPanic(t *testing.T) {
	payload, sentinel := errors.New("close panicked"), errors.New("close failed")
	fallback := captureCleanupFallback(t)

	var (
		order    []int
		reported []error
	)

	instance, err := NewWith(newPoolTestProgram(), WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }))
	if err != nil {
		t.Fatal(err)
	}

	closers := []*disposalCloser{
		{id: 1, order: &order, panic: payload},
		{id: 2, order: &order},
		{id: 3, order: &order, err: sentinel},
		{id: 4, order: &order},
	}
	for _, closer := range closers {
		instance.state.deferred.AddCloser(closer)
	}

	var closeErr error

	if recovered := capturePanic(func() { closeErr = instance.Close() }); recovered != nil {
		t.Fatalf("release panic escaped Close: %v", recovered)
	}

	if len(order) != 4 || order[0] != 1 || order[1] != 2 || order[2] != 3 || order[3] != 4 {
		t.Fatalf("releases = %v, want every closer once in order", order)
	}

	failures := flattenJoined(closeErr)

	var cleanupPanic *runtime.CleanupPanic
	if len(failures) != 2 || !errors.As(failures[0], &cleanupPanic) || cleanupPanic.Payload != payload ||
		len(cleanupPanic.Stack) == 0 || failures[1] != sentinel {
		t.Fatalf("close = %v, want the panic then the error", closeErr)
	}

	again := instance.Close()
	if !errors.Is(again, payload) || !errors.Is(again, sentinel) {
		t.Fatalf("repeated close = %v, want the stored outcome", again)
	}

	for _, closer := range closers {
		if closer.closes != 1 {
			t.Fatalf("closer %d attempted %d times", closer.id, closer.closes)
		}
	}

	// Close returns its failures, so none of them is also reported.
	if len(reported) != 0 || len(*fallback) != 0 {
		t.Fatalf("returned close failures were also reported: %v %v", reported, *fallback)
	}
}

func TestVMCloseRetainsReusableBenchmarkResultFailure(t *testing.T) {
	instance, err := NewWith(newPoolTestProgram(), WithTesting(vmtest.WithBenchmarkMode()))
	if err != nil {
		t.Fatal(err)
	}
	result, err := instance.Run(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	fault := errors.New("benchmark result close")
	var attempts int
	result.AdoptCloser(runtime.NewAcquisition(func() error { attempts++; return fault }))
	for range 2 {
		if err := instance.Close(); !errors.Is(err, fault) {
			t.Fatalf("VM.Close = %v", err)
		}
	}
	if attempts != 1 || result.Close() != nil {
		t.Fatalf("benchmark result retried, attempts %d", attempts)
	}
}
