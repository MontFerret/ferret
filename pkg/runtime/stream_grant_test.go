package runtime_test

import (
	"context"
	"errors"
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
