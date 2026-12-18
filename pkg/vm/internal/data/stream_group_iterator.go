package data

import (
	"context"
	"hash/fnv"
	"io"
	"math"
	"sync"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	streamGroupEvent struct {
		message runtime.Message
		index   int
		closed  bool
	}

	// StreamGroupIterator fans in active arms under one deadline and reports declaration indexes as keys.
	// An exhausted arm is reported once with a None key and its declaration index as the value.
	StreamGroupIterator struct {
		key         runtime.Value
		value       runtime.Value
		group       *StreamGroupValue
		done        chan struct{}
		events      chan streamGroupEvent
		panics      chan int
		cancel      context.CancelFunc
		timer       *time.Timer
		active      []bool
		armCancels  []context.CancelFunc
		exited      []sync.WaitGroup
		workers     sync.WaitGroup
		activeCount int
		timeout     time.Duration
		startOnce   sync.Once
		mu          sync.Mutex
		closed      bool
	}
)

// newStreamGroupIterator defers consumption and its fixed deadline until the first wait.
func newStreamGroupIterator(group *StreamGroupValue, timeout runtime.Duration) *StreamGroupIterator {
	resolvedTimeout := time.Duration(timeout)
	if resolvedTimeout == 0 {
		resolvedTimeout = runtime.DefaultStreamTimeout
	}

	active := make([]bool, len(group.arms))
	for idx := range active {
		active[idx] = true
	}

	it := &StreamGroupIterator{
		group:       group,
		timeout:     resolvedTimeout,
		done:        make(chan struct{}),
		events:      make(chan streamGroupEvent, len(group.arms)),
		panics:      make(chan int, len(group.arms)),
		armCancels:  make([]context.CancelFunc, len(group.arms)),
		active:      active,
		activeCount: len(active),
		value:       runtime.None,
		key:         runtime.None,
	}
	if group.opened != nil {
		it.exited = make([]sync.WaitGroup, len(group.arms))
	}

	return it
}

func (it *StreamGroupIterator) Next(ctx context.Context) error {
	it.mu.Lock()
	closed := it.closed
	exhausted := it.activeCount == 0
	it.mu.Unlock()

	if closed || exhausted {
		return io.EOF
	}

	it.start(ctx)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-it.timer.C:
			return runtime.ErrTimeout
		case panicIndex := <-it.panics:
			it.propagateWorkerPanic(panicIndex)
		case event, open := <-it.events:
			if !open {
				if panicIndex, ok := it.takeWorkerPanic(); ok {
					it.propagateWorkerPanic(panicIndex)
				}

				return io.EOF
			}

			if !it.isActive(event.index) {
				continue
			}

			if event.closed {
				_, err := it.completeArm(event.index)
				if err != nil {
					if it.exited != nil {
						return &ownership.CursorFailure{Cleanup: err}
					}

					return err
				}

				it.mu.Lock()
				it.value = runtime.NewInt(event.index)
				it.key = runtime.None
				it.mu.Unlock()

				return nil
			}

			if err := event.message.Err(); err != nil {
				return err
			}

			// A provider panic must leave the iterator joinable.
			value := event.message.Value()
			it.mu.Lock()
			it.value = value
			it.key = runtime.NewInt(event.index)
			it.mu.Unlock()

			return nil
		}
	}
}

func (it *StreamGroupIterator) Value() runtime.Value {
	it.mu.Lock()
	defer it.mu.Unlock()

	return it.value
}

func (it *StreamGroupIterator) Key() runtime.Value {
	it.mu.Lock()
	defer it.mu.Unlock()

	return it.key
}

// ArmDone prevents queued messages or errors from a satisfied arm from affecting the group.
func (it *StreamGroupIterator) ArmDone(index runtime.Int) error {
	if index < 0 || index > runtime.Int(math.MaxInt) || index >= runtime.Int(len(it.active)) {
		return runtime.Error(runtime.ErrInvalidArgument, "stream group arm index is out of range")
	}

	_, err := it.completeArm(int(index))

	return err
}

func (it *StreamGroupIterator) Close() error {
	if it.exited != nil {
		payload := it.StopReaders()
		err := it.group.Close()
		if payload != nil {
			panic(&ownership.CursorPanic{Payload: payload, Cleanup: err})
		}

		return err
	}

	it.mu.Lock()

	if it.closed {
		it.mu.Unlock()
		return nil
	}

	it.closed = true
	cancel := it.cancel
	armCancels := append([]context.CancelFunc(nil), it.armCancels...)
	timer := it.timer
	it.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	for _, armCancel := range armCancels {
		if armCancel != nil {
			armCancel()
		}
	}

	if timer != nil {
		timer.Stop()
	}

	err := it.group.Close()
	if cancel != nil {
		<-it.done
	}

	if panicIndex, ok := it.takeWorkerPanic(); ok {
		panic(it.group.arms[it.lowestWorkerPanic(panicIndex)].panicValue)
	}

	return err
}

// StopReaders ends the local borrow without settling the subscription.
// A winning ANY arm can race a sibling's Read panic. Join before observing
// the final panic set, outside the mutex and before any physical release.
func (it *StreamGroupIterator) StopReaders() any {
	it.mu.Lock()
	it.closed = true
	cancel, timer := it.cancel, it.timer
	it.mu.Unlock()

	if cancel != nil {
		cancel()
		timer.Stop()
		<-it.done
	}

	if idx, ok := it.takeWorkerPanic(); ok {
		return it.group.arms[it.lowestWorkerPanic(idx)].panicValue
	}

	return nil
}

func (it *StreamGroupIterator) String() string {
	return "[StreamGroupIterator]"
}

func (it *StreamGroupIterator) Hash() uint64 {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte("vm.stream.group.iterator"))

	return hasher.Sum64()
}

func (it *StreamGroupIterator) Copy() runtime.Value {
	return it
}

func (it *StreamGroupIterator) start(ctx context.Context) {
	it.startOnce.Do(func() {
		groupCtx, cancel := context.WithCancel(ctx)
		it.mu.Lock()
		it.cancel = cancel
		it.timer = time.NewTimer(it.timeout)
		it.mu.Unlock()

		for idx, arm := range it.group.arms {
			if it.exited != nil && groupCtx.Err() != nil {
				break
			}

			armCtx, armCancel := context.WithCancel(groupCtx)
			it.mu.Lock()
			it.armCancels[idx] = armCancel
			if it.exited != nil {
				it.exited[idx].Add(1)
			}

			it.mu.Unlock()
			it.workers.Add(1)

			go it.consumeArm(armCtx, idx, arm.stream)
		}

		go func() {
			it.workers.Wait()
			close(it.events)
			close(it.done)
		}()
	})
}

func (it *StreamGroupIterator) consumeArm(ctx context.Context, index int, stream runtime.Stream) {
	defer func() {
		if recovered := recover(); recovered != nil {
			it.group.arms[index].panicValue = recovered
			it.panics <- index
		}

		if it.exited != nil {
			it.exited[index].Done()
		}

		it.workers.Done()
	}()

	if it.exited != nil && ctx.Err() != nil {
		return
	}

	messages := stream.Read(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case message, open := <-messages:
			event := streamGroupEvent{index: index, message: message, closed: !open}
			select {
			case it.events <- event:
			case <-ctx.Done():
				return
			}
			if !open {
				return
			}
		}
	}
}

// propagateWorkerPanic drains every arm worker before re-panicking on the iterator caller.
func (it *StreamGroupIterator) propagateWorkerPanic(first int) {
	it.mu.Lock()
	cancel := it.cancel
	it.mu.Unlock()

	if cancel != nil {
		cancel()
		<-it.done
	}

	panic(it.group.arms[it.lowestWorkerPanic(first)].panicValue)
}

func (it *StreamGroupIterator) lowestWorkerPanic(first int) int {
	selected := first

	for {
		panicIndex, ok := it.takeWorkerPanic()
		if !ok {
			return selected
		}

		if panicIndex < selected {
			selected = panicIndex
		}
	}
}

func (it *StreamGroupIterator) takeWorkerPanic() (int, bool) {
	select {
	case panicIndex := <-it.panics:
		return panicIndex, true
	default:
		return 0, false
	}
}

func (it *StreamGroupIterator) isActive(index int) bool {
	it.mu.Lock()
	defer it.mu.Unlock()

	return index >= 0 && index < len(it.active) && it.active[index]
}

func (it *StreamGroupIterator) completeArm(index int) (int, error) {
	it.mu.Lock()

	if !it.active[index] {
		remaining := it.activeCount
		it.mu.Unlock()

		return remaining, nil
	}

	it.active[index] = false
	it.activeCount--
	remaining := it.activeCount
	cancel := it.armCancels[index]
	it.mu.Unlock()

	if cancel != nil {
		cancel()
		if it.exited != nil {
			it.exited[index].Wait()
		}
	}

	return remaining, it.group.closeArm(index)
}
