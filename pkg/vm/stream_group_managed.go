package vm

import (
	"context"
	"errors"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// openStreamGroup opens every arm of a grouped wait through the producer's
// stream grant, reserving one slot of scope's account before each fresh
// subscription. When a later arm fails, is refused by the budget or panics,
// every arm already opened is settled once in reverse order and the primary
// failure is preserved. This is the activation target for OpStreamGroup in
// Task 2.7e; production dispatch still uses subscribeStreamGroup.
func openStreamGroup(scope, ctx context.Context, descriptors []streamGroupDescriptor) (_ []runtime.OpenedStream, err error) {
	opened := make([]runtime.OpenedStream, 0, len(descriptors))
	completed := false
	defer func() {
		if completed {
			return
		}

		for idx := len(opened) - 1; idx >= 0; idx-- {
			if closeErr := opened[idx].Close(); closeErr != nil {
				err = errors.Join(err, closeErr)
			}
		}
	}()

	for _, descriptor := range descriptors {
		stream, openErr := runtime.OpenScopedStream(scope, ctx, descriptor.observable, runtime.Subscription{
			EventName: descriptor.eventName,
			Options:   descriptor.options,
		})
		if openErr != nil {
			return nil, openErr
		}

		opened = append(opened, stream)
	}

	completed = true

	return opened, nil
}
