package vm

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	waitDeclaration struct {
		runtime.Value
		resolve func(context.Context) (runtime.StreamGrant, error)
	}

	// Let the first factory start before the second arm competes for admission.
	// The two arms remain concurrent even when the second fails or panics.
	gatedSubscription struct {
		runtime.Observable
		firstStarted <-chan struct{}
	}

	waitCanonical struct {
		runtime.ManagedResource
		events <-chan runtime.Message
	}

	waitLoan struct{ *strictObservable }

	waitPanicMessage struct{ payload any }

	// A separate Done channel makes WithCancel register through AfterFunc.
	cancelAtReaderSetup struct {
		context.Context
		done   chan struct{}
		cancel context.CancelFunc
	}
)

func (s *waitCanonical) Read(context.Context) <-chan runtime.Message {
	return s.events
}

func (s *waitCanonical) Close() error {
	panic("bypassed canonical subscription")
}

func (s *waitLoan) Copy() runtime.Value { return s }

func (s *waitLoan) StreamGrant(context.Context, runtime.Subscription) (runtime.StreamGrant, error) {
	s.grants.Add(1)

	return runtime.BorrowedStream(s.stream), nil
}

func (m waitPanicMessage) Err() error           { return nil }
func (m waitPanicMessage) Value() runtime.Value { panic(m.payload) }

func (g gatedSubscription) StreamGrant(ctx context.Context, sub runtime.Subscription) (runtime.StreamGrant, error) {
	select {
	case <-ctx.Done():
		return runtime.StreamGrant{}, ctx.Err()
	case <-g.firstStarted:
		return runtime.FreshStream(func(ctx context.Context) (runtime.Stream, error) {
			return g.Subscribe(ctx, sub)
		}), nil
	}
}

func (d *waitDeclaration) Copy() runtime.Value { return d }

func (d *waitDeclaration) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	panic("bypassed stream grant")
}

func (d *waitDeclaration) StreamGrant(ctx context.Context, _ runtime.Subscription) (runtime.StreamGrant, error) {
	return d.resolve(ctx)
}

func (c *cancelAtReaderSetup) Done() <-chan struct{} { return c.done }

func (c *cancelAtReaderSetup) AfterFunc(f func()) func() bool {
	c.cancel()
	close(c.done)

	return context.AfterFunc(c.Context, f)
}
