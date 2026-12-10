package vm

import (
	"context"
	"errors"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

var errStreamGroupSetupAborted = errors.New("stream group setup aborted")

type (
	streamGroupDescriptor struct {
		observable runtime.Observable
		options    runtime.Map
		outcome    *streamGroupSetupOutcome
		eventName  runtime.String
	}

	streamGroupSetupResult struct {
		stream     runtime.Stream
		err        error
		panicValue any
		panicked   bool
	}

	streamGroupSetupOutcome struct {
		err        error
		panicValue any
		panicked   bool
	}
)

func subscribeStreamGroup(
	ctx context.Context,
	sources, names, options runtime.Value,
) ([]runtime.Stream, error) {
	descriptors, err := coerceStreamGroupDescriptors(ctx, sources, names, options)
	if err != nil {
		return nil, err
	}

	setupCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	streams := make([]runtime.Stream, len(descriptors))
	completed := make(chan int, len(descriptors))

	for idx, descriptor := range descriptors {
		go func(idx int, descriptor streamGroupDescriptor) {
			result := subscribeStreamGroupDescriptor(setupCtx, descriptor)
			streams[idx] = result.stream

			if result.panicked || result.err != nil {
				descriptors[idx].outcome = &streamGroupSetupOutcome{
					err:        result.err,
					panicValue: result.panicValue,
					panicked:   result.panicked,
				}
			}

			completed <- idx
		}(idx, descriptor)
	}

	setupFailed := false

	for range descriptors {
		idx := <-completed
		outcome := descriptors[idx].outcome

		if !setupFailed && outcome != nil {
			setupFailed = true
			cancel(errStreamGroupSetupAborted)
		}
	}

	if !setupFailed {
		return streams, nil
	}

	var setupErr error
	var setupPanic *streamGroupSetupOutcome
	for idx := range descriptors {
		outcome := descriptors[idx].outcome
		if outcome == nil {
			continue
		}

		if outcome.panicked && setupPanic == nil {
			setupPanic = outcome
		}

		if outcome.err != nil {
			setupErr = errors.Join(setupErr, outcome.err)
		}
	}

	if ctxErr := ctx.Err(); ctxErr != nil && !errors.Is(setupErr, ctxErr) {
		setupErr = errors.Join(setupErr, ctxErr)
	}

	closeErr := closeStreamGroupSetup(streams)
	if setupPanic != nil {
		// The first declared setup panic is the primary outcome and must
		// escape unchanged. The rollback failures have no return here, so
		// they go to the boundary that applies the panic policy.
		cleanup.Unwinding(ctx, closeErr)

		panic(setupPanic.panicValue)
	}

	return nil, cleanup.WithFailures(setupErr, closeErr)
}

func subscribeStreamGroupDescriptor(
	ctx context.Context,
	descriptor streamGroupDescriptor,
) (result streamGroupSetupResult) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result.panicValue = recovered
			result.panicked = true
		}

		if result.err != nil && errors.Is(context.Cause(ctx), errStreamGroupSetupAborted) {
			result.err = stripStreamGroupInternalCancellation(result.err)
		}
	}()

	result.stream, result.err = descriptor.observable.Subscribe(ctx, runtime.Subscription{
		EventName: descriptor.eventName,
		Options:   descriptor.options,
	})

	return result
}

func coerceStreamGroupDescriptors(
	ctx context.Context,
	sources, names, options runtime.Value,
) ([]streamGroupDescriptor, error) {
	sourceArray, ok := sources.(*runtime.Array)
	if !ok {
		return nil, runtime.TypeErrorOf(sources, runtime.TypeArray)
	}

	nameArray, ok := names.(*runtime.Array)
	if !ok {
		return nil, runtime.TypeErrorOf(names, runtime.TypeArray)
	}

	optionsArray, ok := options.(*runtime.Array)
	if !ok {
		return nil, runtime.TypeErrorOf(options, runtime.TypeArray)
	}

	length, err := sourceArray.Length(ctx)
	if err != nil {
		return nil, err
	}

	nameLength, err := nameArray.Length(ctx)
	if err != nil {
		return nil, err
	}

	optionsLength, err := optionsArray.Length(ctx)
	if err != nil {
		return nil, err
	}

	if length == 0 {
		return nil, runtime.Error(runtime.ErrInvalidArgument, "stream group must contain at least one arm")
	}

	if nameLength != length || optionsLength != length {
		return nil, runtime.Error(runtime.ErrInvalidArgument, "stream group descriptor arrays must have equal lengths")
	}

	descriptors := make([]streamGroupDescriptor, int(length))
	for idx := runtime.ZeroInt; idx < length; idx++ {
		source, err := sourceArray.At(ctx, idx)
		if err != nil {
			return nil, err
		}

		name, err := nameArray.At(ctx, idx)
		if err != nil {
			return nil, err
		}

		option, err := optionsArray.At(ctx, idx)
		if err != nil {
			return nil, err
		}

		observable, eventName, opts, err := coerceSubscribeArgs(source, name, option)
		if err != nil {
			return nil, err
		}

		descriptors[int(idx)] = streamGroupDescriptor{
			observable: observable,
			eventName:  eventName,
			options:    opts,
		}
	}

	return descriptors, nil
}

// closeStreamGroupSetup rolls back a partial setup. Every established stream
// gets one close attempt in declaration order; a close that panics is recorded
// as a cleanup failure and neither stops the remaining attempts nor replaces
// the setup's own outcome.
func closeStreamGroupSetup(streams []runtime.Stream) error {
	var err error

	for _, stream := range streams {
		if stream == nil {
			continue
		}

		if closeErr := ownership.AttemptRelease(stream.Close); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}

	return err
}

// stripStreamGroupInternalCancellation removes only cancellation leaves caused by setup fail-fast.
func stripStreamGroupInternalCancellation(err error) error {
	if err == nil {
		return nil
	}

	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var remaining error
		for _, nested := range joined.Unwrap() {
			if cleaned := stripStreamGroupInternalCancellation(nested); cleaned != nil {
				remaining = errors.Join(remaining, cleaned)
			}
		}

		return remaining
	}

	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		if errors.Is(err, context.Canceled) || errors.Is(err, errStreamGroupSetupAborted) {
			return stripStreamGroupInternalCancellation(wrapped.Unwrap())
		}
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, errStreamGroupSetupAborted) {
		return nil
	}

	return err
}
