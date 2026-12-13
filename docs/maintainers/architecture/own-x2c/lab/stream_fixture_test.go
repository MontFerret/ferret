package lab

import (
	"context"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	stream     struct{ closes atomic.Int32 }
	observable struct {
		borrowed    bool
		source      *stream
		started     chan struct{}
		other       chan struct{}
		fault, late bool
	}
)

func (s *stream) Read(ctx context.Context) <-chan runtime.Message {
	events := make(chan runtime.Message, 1)
	events <- runtime.NewValueMessage(runtime.Int(7))
	close(events)

	return events
}

func (s *stream) Close() error { s.closes.Add(1); return nil }

func (o *observable) Subscribe(ctx context.Context, _ runtime.Subscription) (runtime.Stream, error) {
	if o.borrowed {
		return o.source, nil
	}

	s, _, err := Private(ctx, func(ctx context.Context) (*stream, func() error, error) {
		close(o.started)
		<-o.other
		if o.fault {
			return nil, nil, errWork
		}

		if o.late {
			<-ctx.Done()
		}

		return o.source, o.source.Close, nil
	})

	return s, err
}
