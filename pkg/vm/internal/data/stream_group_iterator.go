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

	streamGroupReader struct {
		panicValue any
		cancel     context.CancelFunc
		retired    bool
	}

	// A provider can finish Read before its child context observes a caller
	// deadline. The managed guard needs both events before settling a loan.
	managedGroupReader struct {
		canceled <-chan struct{}
		exited   sync.WaitGroup
	}

	// StreamGroupIterator fans in active arms under one deadline and reports declaration indexes as keys.
	// An exhausted arm is reported once with a None key and its declaration index as the value.
	StreamGroupIterator struct {
		key         runtime.Value
		value       runtime.Value
		group       *StreamGroupValue
		done        chan struct{}
		callerDone  <-chan struct{}
		events      chan streamGroupEvent
		panics      chan int
		cancel      context.CancelFunc
		timer       *time.Timer
		readers     []streamGroupReader
		managed     []managedGroupReader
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

	n := group.armCount()
	it := &StreamGroupIterator{
		group:       group,
		timeout:     resolvedTimeout,
		done:        make(chan struct{}),
		events:      make(chan streamGroupEvent, n),
		panics:      make(chan int, n),
		readers:     make([]streamGroupReader, n),
		activeCount: n,
		value:       runtime.None,
		key:         runtime.None,
	}
	if group.managed != nil {
		it.managed = make([]managedGroupReader, n)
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
					if it.managed != nil {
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
	if index < 0 || index > runtime.Int(math.MaxInt) || index >= runtime.Int(len(it.readers)) {
		return runtime.Error(runtime.ErrInvalidArgument, "stream group arm index is out of range")
	}

	_, err := it.completeArm(int(index))

	return err
}

func (it *StreamGroupIterator) Close() error {
	if it.managed != nil {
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
	timer := it.timer
	it.mu.Unlock()

	// Every arm inherits the group cancellation. Only retiring one arm
	// needs its individual cancel function.
	if cancel != nil {
		cancel()
	}

	if timer != nil {
		timer.Stop()
	}

	err := it.group.Close()
	if cancel != nil {
		<-it.done
	}

	if panicIndex, ok := it.takeWorkerPanic(); ok {
		panic(it.readers[it.lowestWorkerPanic(panicIndex)].panicValue)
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
		timer.Stop()
		it.joinReaders(cancel)
	}

	if idx, ok := it.takeWorkerPanic(); ok {
		return it.readers[it.lowestWorkerPanic(idx)].panicValue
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
		if it.managed != nil {
			it.callerDone = ctx.Done()
		}

		it.mu.Lock()
		it.cancel = cancel
		it.timer = time.NewTimer(it.timeout)
		it.mu.Unlock()

		for idx := range it.readers {
			if it.readerStopped(groupCtx) {
				break
			}

			armCtx, armCancel := context.WithCancel(groupCtx)
			it.mu.Lock()
			it.readers[idx].cancel = armCancel
			if it.managed != nil {
				it.managed[idx].exited.Add(1)
			}

			it.mu.Unlock()
			it.workers.Add(1)

			go it.consumeArm(armCtx, idx)
		}

		go func() {
			it.workers.Wait()
			close(it.events)
			close(it.done)
		}()
	})
}

func (it *StreamGroupIterator) readerStopped(ctx context.Context) bool {
	return it.managed != nil && (ctx.Err() != nil || it.callerCanceled())
}

// The caller can close Done before its deadline and cause reach the children.
// In this window a local cancel would replace the reader's outcome with
// context.Canceled. Stop receiving and let the caller's cancellation finish.
func (it *StreamGroupIterator) callerCanceled() bool {
	select {
	case <-it.callerDone:
		return true
	default:
		return false
	}
}

func (it *StreamGroupIterator) joinReaders(cancel context.CancelFunc) {
	if !it.callerCanceled() {
		cancel()
	}

	<-it.done
	for i := range it.managed {
		if canceled := it.managed[i].canceled; canceled != nil {
			<-canceled
		}
	}
}

func (it *StreamGroupIterator) consumeArm(ctx context.Context, index int) {
	defer func() {
		if recovered := recover(); recovered != nil {
			it.readers[index].panicValue = recovered
			it.panics <- index
		}

		if it.managed != nil {
			// A reader canceled before its first receive may never need a
			// private channel. Publish before both joins. completeArm waits
			// on exited and joinReaders observes workers.Wait via it.done.
			it.managed[index].canceled = ctx.Done()
			it.managed[index].exited.Done()
		}

		it.workers.Done()
	}()

	if it.readerStopped(ctx) {
		return
	}

	messages := it.group.stream(index).Read(ctx)
	for {
		// A managed arm can retire during Read or while forwarding an
		// event. Leave the next message with the lender in either case.
		if it.readerStopped(ctx) {
			return
		}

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
		it.joinReaders(cancel)
	}

	panic(it.readers[it.lowestWorkerPanic(first)].panicValue)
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

	return index >= 0 && index < len(it.readers) && !it.readers[index].retired
}

func (it *StreamGroupIterator) completeArm(index int) (int, error) {
	it.mu.Lock()

	reader := &it.readers[index]
	if reader.retired {
		remaining := it.activeCount
		it.mu.Unlock()

		return remaining, nil
	}

	reader.retired = true
	it.activeCount--
	remaining := it.activeCount
	cancel := reader.cancel
	it.mu.Unlock()

	if cancel != nil {
		if !it.callerCanceled() {
			cancel()
		}

		if it.managed != nil {
			it.managed[index].exited.Wait()
			<-it.managed[index].canceled
		}
	}

	return remaining, it.group.closeArm(index)
}
