package runtime_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

var tick = runtime.Subscription{EventName: runtime.String("tick")}

// An Observable without a declaration subscribes afresh; the wait owns that
// subscription and every reading cursor shares the single release.
func TestOpenStreamOwnsLegacySubscriptionOnce(t *testing.T) {
	releaseErr := errors.New("release failed")
	source := &legacyObservable{closeErr: releaseErr}
	opened, err := runtime.OpenStream(t.Context(), source, tick)
	if err != nil {
		t.Fatal(err)
	}

	reader := opened.Iterator(0)
	if value, _, err := reader.Next(t.Context()); err != nil || value != runtime.Int(1) {
		t.Fatalf("read = %v, %v", value, err)
	}

	if err := reader.(interface{ Close() error }).Close(); err != nil || source.last.closes != 0 {
		t.Fatalf("reading cursor released the subscription: closes=%d err=%v", source.last.closes, err)
	}

	if err := opened.Close(); !errors.Is(err, releaseErr) || source.last.closes != 1 {
		t.Fatalf("close = %v, closes = %d", err, source.last.closes)
	}

	if err := opened.Close(); err != nil || source.last.closes != 1 {
		t.Fatalf("repeated close = %v, closes = %d", err, source.last.closes)
	}

	if err := opened.Publish(); !errors.Is(err, runtime.ErrAcquisitionSettled) {
		t.Fatalf("publish after close = %v", err)
	}
}

func TestOpenStreamHonorsDeclarations(t *testing.T) {
	lent := newCountingStream(runtime.Int(7))
	borrowed := &providerObservable{grant: func(context.Context, runtime.Subscription) (runtime.StreamGrant, error) {
		return runtime.BorrowedStream(lent), nil
	}}
	opened, err := runtime.OpenStream(t.Context(), borrowed, tick)
	if err != nil {
		t.Fatal(err)
	}

	if opened.Stream() != lent || borrowed.subscribes != 0 {
		t.Fatal("borrowed grant subscribed")
	}

	if err := opened.Close(); err != nil || lent.closes != 0 {
		t.Fatalf("loan released: closes=%d err=%v", lent.closes, err)
	}

	if err := opened.Publish(); err != nil {
		t.Fatalf("publishing a loan = %v", err)
	}

	fresh := &providerObservable{}
	fresh.grant = func(context.Context, runtime.Subscription) (runtime.StreamGrant, error) {
		return runtime.FreshStream(func(ctx context.Context) (runtime.Stream, error) { return fresh.Subscribe(ctx, tick) }), nil
	}
	opened, err = runtime.OpenStream(t.Context(), fresh, tick)
	if err != nil {
		t.Fatal(err)
	}

	if err := opened.Publish(); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatalf("standalone publish = %v", err)
	}

	if err := opened.Close(); err != nil || fresh.subscribes != 1 || fresh.last.closes != 1 {
		t.Fatalf("fresh close = %v, subscribes = %d, closes = %d", err, fresh.subscribes, fresh.last.closes)
	}

	zero := &providerObservable{grant: func(context.Context, runtime.Subscription) (runtime.StreamGrant, error) {
		return runtime.StreamGrant{}, nil
	}}
	if _, err := runtime.OpenStream(t.Context(), zero, tick); !errors.Is(err, runtime.ErrInvalidAcquisition) {
		t.Fatalf("zero grant = %v", err)
	}

	if _, err := runtime.OpenStream(t.Context(), nil, tick); !errors.Is(err, runtime.ErrInvalidArgument) {
		t.Fatalf("nil observable = %v", err)
	}
}

// An immediately available message still belongs to the lender if the
// caller cancels the next receive or the cursor has already been closed.
func TestOpenedStreamReadyLoan(t *testing.T) {
	lent := newCountingStream(runtime.Int(5), runtime.Int(7))
	source := &providerObservable{grant: func(context.Context, runtime.Subscription) (runtime.StreamGrant, error) {
		return runtime.BorrowedStream(lent), nil
	}}
	opened, err := runtime.OpenScopedStream(&ownership.StreamScope{}, t.Context(), source, tick)
	if err != nil {
		t.Fatal(err)
	}

	reader := opened.Iterator(0)
	if value, _, err := reader.Next(t.Context()); err != nil || value != runtime.Int(5) {
		t.Fatalf("first message = %v, %v", value, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := reader.Next(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled receive = %v", err)
	}

	if err := reader.(io.Closer).Close(); err != nil {
		t.Fatal(err)
	}

	if _, _, err := reader.Next(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("closed receive = %v", err)
	}

	if err := opened.Close(); err != nil || lent.reads != 1 || lent.closes != 0 || len(lent.events) != 1 {
		t.Fatalf("reads=%d closes=%d pending=%d err=%v", lent.reads, lent.closes, len(lent.events), err)
	}

	if got := (<-lent.events).Value(); got != runtime.Int(7) {
		t.Fatalf("lender's pending message = %v", got)
	}
}

// Borrowing skips admission. The compiled wait still owns cancellation,
// including when only the concrete type of the scope is available.
func TestOpenedStreamCanceledLoan(t *testing.T) {
	for _, scope := range []context.Context{
		&ownership.StreamScope{}, (*ownership.StreamScope)(nil),
		&ownership.StreamGroupScope{}, (*ownership.StreamGroupScope)(nil),
	} {
		lent := newCountingStream(runtime.Int(7))
		source := &providerObservable{grant: func(context.Context, runtime.Subscription) (runtime.StreamGrant, error) {
			return runtime.BorrowedStream(lent), nil
		}}
		opened, err := runtime.OpenScopedStream(scope, t.Context(), source, tick)
		if err != nil {
			t.Fatal(err)
		}

		reader := opened.Iterator(0)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, _, err := reader.Next(ctx); !errors.Is(err, context.Canceled) || lent.reads != 0 || len(lent.events) != 1 {
			t.Fatalf("scope=%#v receive=%v reads=%d pending=%d", scope, err, lent.reads, len(lent.events))
		}

		if err := reader.(io.Closer).Close(); err != nil {
			t.Fatal(err)
		}

		if err := opened.Close(); err != nil || lent.closes != 0 {
			t.Fatalf("scope=%#v close=%v releases=%d", scope, err, lent.closes)
		}
	}
}

func TestOpenStreamReservesUnderIssuedAuthority(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	first, second, published := &legacyObservable{}, &legacyObservable{}, &legacyObservable{}
	_, err = invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (runtime.Value, error) {
		opened, err := runtime.OpenStream(call, first, tick)
		if err != nil {
			return nil, err
		}

		if _, err := runtime.OpenStream(call, second, tick); !errors.Is(err, runtime.ErrAcquisitionLimit) || second.subscribes != 0 {
			t.Fatalf("second subscription at capacity = %v, subscribes = %d", err, second.subscribes)
		}

		if err := opened.Close(); err != nil || first.last.closes != 1 {
			t.Fatalf("close = %v, closes = %d", err, first.last.closes)
		}

		opened, err = runtime.OpenStream(call, published, tick)
		if err != nil {
			return nil, err
		}

		if err := opened.Publish(); err != nil {
			return nil, err
		}

		if err := opened.Close(); err != nil || published.last.closes != 0 {
			t.Fatalf("close after publish = %v, closes = %d", err, published.last.closes)
		}

		return runtime.None, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := owner.Drain(); err != nil || published.last.closes != 1 {
		t.Fatalf("drain = %v, published closes = %d", err, published.last.closes)
	}
}
