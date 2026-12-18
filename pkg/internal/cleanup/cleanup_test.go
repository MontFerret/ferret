package cleanup_test

import (
	"bytes"
	"context"
	"errors"

	"log"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
)

func captureFallback(t *testing.T) *[]error {
	t.Helper()

	var got []error

	t.Cleanup(cleanup.SetFallback(func(err error) { got = append(got, err) }))

	return &got
}

func TestReportDeliversTheActualErrorOnce(t *testing.T) {
	fallback := captureFallback(t)
	first, second := errors.New("first"), errors.New("second")
	joined := errors.Join(first, second)

	var got []error

	cleanup.Report(func(err error) { got = append(got, err) }, joined)

	if len(got) != 1 || got[0] != joined {
		t.Fatalf("reporter received %v, want the joined error once", got)
	}

	if !errors.Is(got[0], first) || !errors.Is(got[0], second) {
		t.Fatalf("joined causes lost: %v", got[0])
	}

	if len(*fallback) != 0 {
		t.Fatalf("fallback used beside a working reporter: %v", *fallback)
	}
}

func TestReportIgnoresNil(t *testing.T) {
	fallback := captureFallback(t)
	calls := 0

	cleanup.Report(func(error) { calls++ }, nil)
	cleanup.Report(nil, nil)

	if calls != 0 || len(*fallback) != 0 {
		t.Fatalf("nil error reported: reporter=%d fallback=%d", calls, len(*fallback))
	}
}

func TestNilReporterUsesStandardLogger(t *testing.T) {
	var buffer bytes.Buffer

	previous, flags := log.Writer(), log.Flags()
	log.SetOutput(&buffer)
	log.SetFlags(0)

	t.Cleanup(func() {
		log.SetOutput(previous)
		log.SetFlags(flags)
	})

	cleanup.Report(nil, errors.New("disposal failed"))

	if got := buffer.String(); !strings.Contains(got, "disposal failed") || !strings.Contains(got, "cleanup failure") {
		t.Fatalf("standard logger received %q", got)
	}
}

func TestReporterPanicSendsOriginalDiagnosticToFallback(t *testing.T) {
	fallback := captureFallback(t)
	diagnostic := errors.New("secondary")
	calls := 0

	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Fatalf("reporter panic escaped: %v", recovered)
			}
		}()

		cleanup.Report(func(error) {
			calls++

			panic("reporter failed")
		}, diagnostic)
	}()

	if calls != 1 {
		t.Fatalf("reporter called %d times, want 1", calls)
	}

	if len(*fallback) != 1 || (*fallback)[0] != diagnostic {
		t.Fatalf("fallback received %v, want the original diagnostic once", *fallback)
	}
}

func TestScopeTakesEachOccurrenceOnceInOrder(t *testing.T) {
	fallback := captureFallback(t)
	sentinel := errors.New("sentinel")
	other := errors.New("other")
	scope := cleanup.NewScope(nil)

	scope.Defer(sentinel)
	scope.Defer(nil)
	scope.Defer(other)
	scope.Defer(sentinel)

	taken := scope.Seal()

	joined, ok := taken.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("taken error %T is not a join", taken)
	}

	if got := joined.Unwrap(); len(got) != 3 || got[0] != sentinel || got[1] != other || got[2] != sentinel {
		t.Fatalf("taken %v, want sentinel, other, sentinel", got)
	}

	if again := scope.Seal(); again != nil {
		t.Fatalf("second take returned %v", again)
	}

	if len(*fallback) != 0 {
		t.Fatalf("pending failures were also reported: %v", *fallback)
	}
}

func TestSealedScopeReportsLateDeposits(t *testing.T) {
	fallback := captureFallback(t)
	pending, late := errors.New("pending"), errors.New("late")

	var reported []error

	scope := cleanup.NewScope(func(err error) { reported = append(reported, err) })
	scope.Defer(pending)

	if got := scope.Seal(); !errors.Is(got, pending) {
		t.Fatalf("seal returned %v, want the pending failure", got)
	}

	scope.Defer(late)

	if len(reported) != 1 || reported[0] != late {
		t.Fatalf("late deposit reported as %v", reported)
	}

	if got := scope.Seal(); got != nil {
		t.Fatalf("sealed scope still held %v", got)
	}

	if len(*fallback) != 0 {
		t.Fatalf("fallback used beside the scope reporter: %v", *fallback)
	}
}

func TestUnwindingUsesTheNearestScopeOrTheFallback(t *testing.T) {
	fallback := captureFallback(t)
	routed, standalone := errors.New("routed"), errors.New("standalone")
	scope := cleanup.NewScope(nil)
	ctx := cleanup.WithScope(context.Background(), scope)

	cleanup.Unwinding(context.WithValue(ctx, struct{}{}, 1), routed)
	cleanup.Unwinding(context.Background(), standalone)
	cleanup.Unwinding(ctx, nil)

	if got := scope.Seal(); got == nil || !errors.Is(got, routed) || errors.Is(got, standalone) {
		t.Fatalf("scope received %v", got)
	}

	if len(*fallback) != 1 || (*fallback)[0] != standalone {
		t.Fatalf("fallback received %v, want only the standalone failure", *fallback)
	}

	if cleanup.ScopeOf(context.Background()) != nil || cleanup.ScopeOf(ctx) != scope {
		t.Fatal("ScopeOf did not resolve the carried scope")
	}
}

func TestBoundarySettlesEveryOccurrenceBeforeDelivery(t *testing.T) {
	var reports []error
	scope := cleanup.NewScope(func(err error) { reports = append(reports, err) })
	fault := errors.New("release")
	for range 100 {
		scope.Defer(fault)
	}
	result := scope.Seal()
	if len(reports) != 0 {
		t.Fatalf("reported %d occurrences before the boundary selected its return channel", len(reports))
	}
	joined := result.(interface{ Unwrap() []error }).Unwrap()
	if len(joined) != 100 {
		t.Fatalf("returned %d occurrences, want 100", len(joined))
	}
	for _, err := range joined {
		if err != fault {
			t.Fatalf("lost occurrence identity: %v", err)
		}
	}
}
