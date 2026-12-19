package data

import (
	"errors"
	"hash/fnv"
	"sync"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// StreamGroupValue owns either the default close-once arms or the
	// managed handles. Only managed groups need a separate commit order.
	StreamGroupValue struct {
		managed *managedStreamGroup
		arms    []streamGroupArm
	}

	streamGroupArm struct {
		stream    runtime.Stream
		closeErr  error
		closeOnce sync.Once
	}

	managedStreamGroup struct {
		opened []runtime.OpenedStream
		order  []int
	}
)

// NewStreamGroupValue creates one VM-owned value that closes every subscription.
func NewStreamGroupValue(streams []runtime.Stream) runtime.Value {
	arms := make([]streamGroupArm, len(streams))
	for idx, stream := range streams {
		arms[idx].stream = stream
	}

	return &StreamGroupValue{arms: arms}
}

// NewManagedStreamGroup retains declaration order for reads and the account's
// actual commit order for settlement. Loans never appear in order.
func NewManagedStreamGroup(opened []runtime.OpenedStream, order []int) *StreamGroupValue {
	return &StreamGroupValue{managed: &managedStreamGroup{opened: opened, order: order}}
}

func (v *StreamGroupValue) Iterate(timeout runtime.Duration) IteratorState {
	return newStreamGroupIterator(v, timeout)
}

func (v *StreamGroupValue) Close() error {
	var errs []error

	if m := v.managed; m != nil {
		// The guard has joined every reader. Retired handles return nil.
		for i := len(m.order) - 1; i >= 0; i-- {
			if err := v.closeArm(m.order[i]); err != nil {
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

func (v *StreamGroupValue) armCount() int {
	if v.managed != nil {
		return len(v.managed.opened)
	}

	return len(v.arms)
}

func (v *StreamGroupValue) stream(idx int) runtime.Stream {
	if v.managed != nil {
		return v.managed.opened[idx].Stream()
	}

	return v.arms[idx].stream
}

func (v *StreamGroupValue) closeArm(idx int) error {
	if idx < 0 || idx >= v.armCount() {
		return runtime.Error(runtime.ErrInvalidArgument, "stream group arm index is out of range")
	}

	if v.managed != nil {
		return v.managed.opened[idx].Close()
	}

	arm := &v.arms[idx]
	arm.closeOnce.Do(func() {
		if arm.stream != nil {
			arm.closeErr = arm.stream.Close()
		}
	})

	return arm.closeErr
}
