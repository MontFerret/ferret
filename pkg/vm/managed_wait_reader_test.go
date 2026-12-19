package vm

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestManagedWaitReaderExit(t *testing.T) {
	for _, path := range []string{"winner", "loan", "cancel", "read", "message panic", "reader panic", "late panic"} {
		t.Run(path, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				checkWaitReaderExit(t, level, policy, path)
			})
		})
	}
}

func TestManagedWaitSilentSingle(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		cause := errors.New("silent channel")
		obs := newOpenStrictObservable(func(context.Context) { cancel(cause) })
		m := mustNewVM(t, mustCompileAt(t, level, "RETURN WAITFOR EVENT 'a' IN @a TIMEOUT 1m ON ERROR RETURN 9"),
			WithResourceLimit(1), WithPanicPolicy(policy))
		out, payload, err := runWithin(t, ctx, m, mustNewEnvironment(t, WithParam("a", obs)))
		requireManaged(t, m.Close())
		if out != nil || payload != nil || !errors.Is(err, context.Canceled) || !errors.Is(err, cause) || obs.stream.closeCount() != 1 {
			t.Fatalf("out=%v err=%v panic=%v closes=%d", out, err, payload, obs.stream.closeCount())
		}
	})
}

func checkWaitReaderExit(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy, path string) {
	t.Helper()
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	work, release := errors.New("reader"), errors.New("release")
	entered, exited := make(chan struct{}), make(chan struct{})
	b := newOpenStrictObservable(func(ctx context.Context) {
		defer close(exited)
		close(entered)
		<-ctx.Done()
		if path == "late panic" {
			panic(work)
		}
	})
	a := newOpenStrictObservable(func(ctx context.Context) {
		select {
		case <-entered:
		case <-ctx.Done():
			return
		}

		switch path {
		case "cancel":
			cancel(work)
		case "reader panic":
			panic(work)
		}
	})
	a.stream.events = make(chan runtime.Message, 1)
	switch path {
	case "message panic":
		a.stream.events <- waitPanicMessage{work}
	case "read":
		a.stream.events <- runtime.NewErrorMessage(work)
	case "cancel", "reader panic":
	default:
		a.stream.events <- runtime.NewValueMessage(runtime.Int(5))
	}

	checkExit := func() {
		select {
		case <-exited:
		default:
			t.Error("sibling still inside Read")
		}
	}
	closeArm := func() error {
		checkExit()
		if path == "winner" || path == "loan" {
			return nil
		}

		return release
	}
	var peer runtime.Value = &traversalObservable{b, closeArm}
	wantCloses := 1
	if path == "loan" {
		peer = &waitLoan{b}
		wantCloses = 0
	}

	const query = "RETURN WAITFOR EVENT ANY { 'a' IN @a 'b' IN @b } TRIGGER ()"
	var reports []error
	m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
		WithCleanupReporter(func(err error) { reports = append(reports, err) }))
	out, payload, err := runWithin(t, ctx, m, mustNewEnvironment(t, WithParam("a", &traversalObservable{a, closeArm}), WithParam("b", peer)))
	checkExit()
	if a.stream.closeCount() != 1 || b.stream.closeCount() != wantCloses {
		t.Fatalf("a closed %d times, b closed %d times", a.stream.closeCount(), b.stream.closeCount())
	}

	switch {
	case path == "winner" || path == "loan":
		requireManaged(t, err)
		if out == nil || out.Root() != runtime.Int(5) || payload != nil || len(reports) != 0 {
			t.Fatalf("out=%v panic=%v reports=%v", out, payload, reports)
		}

		requireManaged(t, out.Close())
	case policy == PanicPropagate && path != "cancel" && path != "read":
		if err != nil || out != nil || payload != work || len(reports) != 1 ||
			!slices.Equal(traversalCauses(reports[0]), []error{release, release}) {
			t.Fatalf("out=%v err=%v panic=%v reports=%v", out, err, payload, reports)
		}
	default:
		want := []error{work, release, release}
		if path == "cancel" {
			want = append([]error{context.Canceled}, want...)
		}

		if out != nil || payload != nil || len(reports) != 0 || !slices.Equal(traversalCauses(err), want) {
			t.Fatalf("out=%v causes=%v panic=%v reports=%v", out, traversalCauses(err), payload, reports)
		}
	}

	// The first attempt has finished, including propagation. Reuse both
	// slots and the same compiled registers with an entirely new request.
	next := newStrictObservable(runtime.NewValueMessage(runtime.Int(8)))
	other := newOpenStrictObservable(nil)
	reports = nil
	out, payload, err = runWithin(t, t.Context(), m, mustNewEnvironment(t, WithParam("a", next), WithParam("b", other)))
	requireManaged(t, err)
	if payload != nil || out == nil || out.Root() != runtime.Int(8) || next.stream.closeCount() != 1 || other.stream.closeCount() != 1 {
		t.Fatalf("reuse out=%v panic=%v closes=%d/%d", out, payload, next.stream.closeCount(), other.stream.closeCount())
	}

	requireManaged(t, out.Close())
	requireManaged(t, m.Close())
	if len(reports) != 0 {
		t.Fatalf("cleanup replayed at reuse or close: %v", reports)
	}
}
