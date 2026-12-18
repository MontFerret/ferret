package data

import (
	"errors"
	"hash/fnv"
	"sync"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	streamGroupArm struct {
		stream     runtime.Stream
		closeErr   error
		panicValue any
		closeOnce  sync.Once
	}

	// StreamGroupValue owns the subscriptions established for one grouped wait.
	StreamGroupValue struct {
		arms   []*streamGroupArm
		opened []runtime.OpenedStream
		order  []int
	}
)

// NewStreamGroupValue creates one VM-owned value that closes every subscription.
func NewStreamGroupValue(streams []runtime.Stream) runtime.Value {
	arms := make([]*streamGroupArm, len(streams))

	for idx, stream := range streams {
		arms[idx] = &streamGroupArm{stream: stream}
	}

	return &StreamGroupValue{arms: arms}
}

// NewManagedStreamGroup retains declaration order for reads and the account's
// actual commit order for settlement. Loans never appear in order.
func NewManagedStreamGroup(opened []runtime.OpenedStream, order []int) *StreamGroupValue {
	arms := make([]*streamGroupArm, len(opened))
	for idx, stream := range opened {
		arms[idx] = &streamGroupArm{stream: stream.Stream()}
	}

	return &StreamGroupValue{arms: arms, opened: opened, order: order}
}

func (v *StreamGroupValue) Iterate(timeout runtime.Duration) IteratorState {
	return newStreamGroupIterator(v, timeout)
}

func (v *StreamGroupValue) Close() error {
	var errs []error

	if v.opened != nil {
		// The guard has joined every reader. Retired handles return nil.
		for i := len(v.order) - 1; i >= 0; i-- {
			if err := v.closeArm(v.order[i]); err != nil {
				errs = append(errs, err)
			}
		}

		return ownership.Join(errs...)
	}

	for idx := range v.arms {
		if err := v.closeArm(idx); err != nil {
			errs = append(errs, err)
		}

	}

	return errors.Join(errs...)
}

func (v *StreamGroupValue) String() string {
	return "[StreamGroup]"
}

func (v *StreamGroupValue) Hash() uint64 {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte("vm.stream.group"))

	return hasher.Sum64()
}

func (v *StreamGroupValue) Copy() runtime.Value {
	return v
}

func (v *StreamGroupValue) closeArm(idx int) error {
	if idx < 0 || idx >= len(v.arms) {
		return runtime.Error(runtime.ErrInvalidArgument, "stream group arm index is out of range")
	}

	if v.opened != nil {
		return v.opened[idx].Close()
	}

	arm := v.arms[idx]
	arm.closeOnce.Do(func() {
		if arm.stream != nil {
			arm.closeErr = arm.stream.Close()
		}
	})

	return arm.closeErr
}
