package data

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestStreamGroupIteratorUsesOneFixedDeadline(t *testing.T) {
	stream := newStreamGroupTestStream(1)
	iterator := NewStreamGroupValue([]runtime.Stream{stream}).(*StreamGroupValue).Iterate(runtime.Duration(50 * time.Millisecond))

	started := time.Now()
	time.AfterFunc(30*time.Millisecond, func() {
		stream.messages <- runtime.NewValueMessage(runtime.NewString("event"))
	})
	if err := iterator.Next(context.Background()); err != nil {
		t.Fatalf("first event: %v", err)
	}

	secondStarted := time.Now()
	err := iterator.Next(context.Background())
	if !errors.Is(err, runtime.ErrTimeout) {
		t.Fatalf("expected fixed deadline timeout, got %v", err)
	}
	if secondElapsed := time.Since(secondStarted); secondElapsed >= 40*time.Millisecond {
		t.Fatalf("second wait restarted the deadline: %s", secondElapsed)
	}
	if total := time.Since(started); total >= 70*time.Millisecond {
		t.Fatalf("group deadline exceeded expected bound: %s", total)
	}

	if err := iterator.(interface{ Close() error }).Close(); err != nil {
		t.Fatalf("close iterator: %v", err)
	}
}

func TestStreamGroupIteratorReportsClosedArmAndContinues(t *testing.T) {
	first := newStreamGroupTestStream(0)
	second := newStreamGroupTestStream(1)
	close(first.messages)

	iterator := NewStreamGroupValue([]runtime.Stream{first, second}).(*StreamGroupValue).
		Iterate(runtime.Duration(time.Second)).(*StreamGroupIterator)

	if err := iterator.Next(context.Background()); err != nil {
		t.Fatalf("closed arm notification: %v", err)
	}
	if iterator.Key() != runtime.None {
		t.Fatalf("expected None closure key, got %v", iterator.Key())
	}
	if got := iterator.Value(); got != runtime.NewInt(0) {
		t.Fatalf("expected closed arm index 0, got %v", got)
	}
	if got := first.closeCount.Load(); got != 1 {
		t.Fatalf("expected exhausted arm to close once, got %d", got)
	}
	if got := second.closeCount.Load(); got != 0 {
		t.Fatalf("remaining arm closed before group completion: %d", got)
	}

	second.messages <- runtime.NewValueMessage(runtime.NewString("second"))
	if err := iterator.Next(context.Background()); err != nil {
		t.Fatalf("remaining arm event: %v", err)
	}
	if got := iterator.Key(); got != runtime.NewInt(1) {
		t.Fatalf("expected remaining arm index 1, got %v", got)
	}
	if got := iterator.Value(); got != runtime.NewString("second") {
		t.Fatalf("expected remaining arm event, got %v", got)
	}

	if err := iterator.Close(); err != nil {
		t.Fatalf("close iterator: %v", err)
	}
	if got := first.closeCount.Load(); got != 1 {
		t.Fatalf("group cleanup closed exhausted arm %d times", got)
	}
	if got := second.closeCount.Load(); got != 1 {
		t.Fatalf("expected remaining arm cleanup, got %d closes", got)
	}
	select {
	case <-iterator.done:
	default:
		t.Fatal("iterator workers remained active after close")
	}
}

func TestStreamGroupIteratorReportsEveryClosureBeforeEOF(t *testing.T) {
	first := newStreamGroupTestStream(0)
	second := newStreamGroupTestStream(0)
	close(first.messages)

	iterator := NewStreamGroupValue([]runtime.Stream{first, second}).(*StreamGroupValue).
		Iterate(runtime.Duration(time.Second)).(*StreamGroupIterator)

	if err := iterator.Next(context.Background()); err != nil {
		t.Fatalf("first closure: %v", err)
	}
	if iterator.Key() != runtime.None || iterator.Value() != runtime.NewInt(0) {
		t.Fatalf("unexpected first closure notification: key=%v value=%v", iterator.Key(), iterator.Value())
	}

	close(second.messages)
	if err := iterator.Next(context.Background()); err != nil {
		t.Fatalf("second closure: %v", err)
	}
	if iterator.Key() != runtime.None || iterator.Value() != runtime.NewInt(1) {
		t.Fatalf("unexpected second closure notification: key=%v value=%v", iterator.Key(), iterator.Value())
	}

	if err := iterator.Next(context.Background()); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF after every closure notification, got %v", err)
	}
	if err := iterator.Close(); err != nil {
		t.Fatalf("close iterator: %v", err)
	}
	if got := first.closeCount.Load(); got != 1 {
		t.Fatalf("expected first arm to close once, got %d", got)
	}
	if got := second.closeCount.Load(); got != 1 {
		t.Fatalf("expected second arm to close once, got %d", got)
	}
}

func TestStreamGroupIteratorSuppressesClosureFromCompletedArm(t *testing.T) {
	first := newStreamGroupTestStream(1)
	second := newStreamGroupTestStream(1)
	first.messages <- runtime.NewValueMessage(runtime.NewString("first"))
	close(first.messages)

	iterator := NewStreamGroupValue([]runtime.Stream{first, second}).(*StreamGroupValue).
		Iterate(runtime.Duration(time.Second)).(*StreamGroupIterator)
	if err := iterator.Next(context.Background()); err != nil {
		t.Fatalf("first event: %v", err)
	}
	if err := iterator.ArmDone(0); err != nil {
		t.Fatalf("complete first arm: %v", err)
	}

	second.messages <- runtime.NewValueMessage(runtime.NewString("second"))
	if err := iterator.Next(context.Background()); err != nil {
		t.Fatalf("second event after completed-arm closure: %v", err)
	}
	if got := iterator.Key(); got != runtime.NewInt(1) {
		t.Fatalf("expected second arm, got key %v", got)
	}

	if err := iterator.Close(); err != nil {
		t.Fatalf("close iterator: %v", err)
	}
	if got := first.closeCount.Load(); got != 1 {
		t.Fatalf("expected completed arm to close once, got %d", got)
	}
	if got := second.closeCount.Load(); got != 1 {
		t.Fatalf("expected remaining arm to close once, got %d", got)
	}
}

func TestStreamGroupIteratorIgnoresCompletedArmErrors(t *testing.T) {
	first := newStreamGroupTestStream(2)
	second := newStreamGroupTestStream(1)
	first.messages <- runtime.NewValueMessage(runtime.NewString("first"))
	first.messages <- runtime.NewErrorMessage(errors.New("late error"))

	iterator := NewStreamGroupValue([]runtime.Stream{first, second}).(*StreamGroupValue).
		Iterate(runtime.Duration(time.Second)).(*StreamGroupIterator)
	if err := iterator.Next(context.Background()); err != nil {
		t.Fatalf("first event: %v", err)
	}
	if got := iterator.Key(); got != runtime.NewInt(0) {
		t.Fatalf("expected first arm, got key %v", got)
	}
	if err := iterator.ArmDone(0); err != nil {
		t.Fatalf("complete first arm: %v", err)
	}

	second.messages <- runtime.NewValueMessage(runtime.NewString("second"))
	if err := iterator.Next(context.Background()); err != nil {
		t.Fatalf("second event after completed-arm error: %v", err)
	}
	if got := iterator.Key(); got != runtime.NewInt(1) {
		t.Fatalf("expected second arm, got key %v", got)
	}

	if err := iterator.Close(); err != nil {
		t.Fatalf("close iterator: %v", err)
	}
	if got := first.closeCount.Load(); got != 1 {
		t.Fatalf("expected completed arm to close once, got %d", got)
	}
	if got := second.closeCount.Load(); got != 1 {
		t.Fatalf("expected remaining arm to close once, got %d", got)
	}
	if err := iterator.Close(); err != nil {
		t.Fatalf("repeat close: %v", err)
	}
	if got := first.closeCount.Load(); got != 1 {
		t.Fatalf("repeated close closed first arm %d times", got)
	}
}

func TestStreamGroupIteratorRejectsInvalidArmIndexesWithoutClosingArm(t *testing.T) {
	stream := newStreamGroupTestStream(1)
	iterator := NewStreamGroupValue([]runtime.Stream{stream}).(*StreamGroupValue).
		Iterate(runtime.Duration(time.Second)).(*StreamGroupIterator)
	t.Cleanup(func() {
		if err := iterator.Close(); err != nil {
			t.Errorf("close iterator: %v", err)
		}
	})

	for _, index := range []runtime.Int{-1, 1, runtime.NewInt64(1 << 32)} {
		err := iterator.ArmDone(index)
		if !errors.Is(err, runtime.ErrInvalidArgument) {
			t.Fatalf("expected invalid argument for arm index %d, got %v", index, err)
		}

		if !iterator.active[0] || iterator.activeCount != 1 {
			t.Fatalf("arm index %d changed active state: active=%v count=%d", index, iterator.active, iterator.activeCount)
		}

		if got := stream.closeCount.Load(); got != 0 {
			t.Fatalf("arm index %d closed stream %d times", index, got)
		}
	}
}

func TestStreamGroupIteratorPropagatesReadPanicByDeclarationOrder(t *testing.T) {
	first := newStreamGroupTestStream(0)
	first.readPanic = "first read panic"
	second := newStreamGroupTestStream(0)
	second.readPanic = "second read panic"
	iterator := NewStreamGroupValue([]runtime.Stream{first, second}).(*StreamGroupValue).
		Iterate(runtime.Duration(time.Second)).(*StreamGroupIterator)

	got := captureStreamGroupPanic(func() {
		_ = iterator.Next(context.Background())
	})
	if got != "first read panic" {
		t.Fatalf("expected first read panic, got %v", got)
	}

	if err := iterator.Close(); err != nil {
		t.Fatalf("close iterator: %v", err)
	}

	if first.closeCount.Load() != 1 || second.closeCount.Load() != 1 {
		t.Fatalf("expected both streams closed once, got first=%d second=%d", first.closeCount.Load(), second.closeCount.Load())
	}
}

// A worker's read panic that no Next observed is an execution fault. Close
// finishes the cleanup and joins the worker, reports only its own cleanup
// result, and leaves the original payload for the owner to take once.
func TestStreamGroupIteratorCloseCarriesPendingReadPanic(t *testing.T) {
	stream := newStreamGroupTestStream(0)
	stream.readPanic = "read panic"
	iterator := NewStreamGroupValue([]runtime.Stream{stream}).(*StreamGroupValue).
		Iterate(runtime.Duration(time.Second)).(*StreamGroupIterator)
	iterator.start(context.Background())
	<-iterator.done

	var closeErr error

	got := captureStreamGroupPanic(func() {
		closeErr = iterator.Close()
	})
	if got != nil {
		t.Fatalf("close panicked with %v", got)
	}

	if closeErr != nil {
		t.Fatalf("a read panic is not a cleanup failure, got %v", closeErr)
	}

	var carrier FaultCarrier = iterator

	if payload, ok := carrier.TakeFault(); !ok || payload != "read panic" {
		t.Fatalf("expected pending read panic, got %v (%t)", payload, ok)
	}

	if payload, ok := carrier.TakeFault(); ok {
		t.Fatalf("fault delivered twice: %v", payload)
	}

	if got := stream.closeCount.Load(); got != 1 {
		t.Fatalf("expected stream close once, got %d", got)
	}
}

// A close that panics does not hide the worker's fault or stop the other
// arms: the release panic is a cleanup failure, the read panic stays a fault.
func TestStreamGroupIteratorCloseSeparatesReleasePanicFromReadPanic(t *testing.T) {
	failing := newStreamGroupTestStream(0)
	failing.readPanic = "read panic"
	failing.closePanic = "close panic"
	healthy := newStreamGroupTestStream(0)
	iterator := NewStreamGroupValue([]runtime.Stream{failing, healthy}).(*StreamGroupValue).
		Iterate(runtime.Duration(time.Second)).(*StreamGroupIterator)
	iterator.start(context.Background())

	var closeErr error

	got := captureStreamGroupPanic(func() {
		closeErr = iterator.Close()
	})
	if got != nil {
		t.Fatalf("close panicked with %v", got)
	}

	var cleanupPanic *runtime.CleanupPanic
	if !errors.As(closeErr, &cleanupPanic) || cleanupPanic.Payload != "close panic" {
		t.Fatalf("expected the release panic as a cleanup failure, got %v", closeErr)
	}

	if payload, ok := iterator.TakeFault(); !ok || payload != "read panic" {
		t.Fatalf("expected pending read panic, got %v (%t)", payload, ok)
	}

	if failing.closeCount.Load() != 1 || healthy.closeCount.Load() != 1 {
		t.Fatalf("expected each arm closed once, got failing=%d healthy=%d", failing.closeCount.Load(), healthy.closeCount.Load())
	}

	if err := iterator.Close(); err != nil {
		t.Fatalf("repeated close: %v", err)
	}

	if failing.closeCount.Load() != 1 {
		t.Fatal("repeated close retried a failed release")
	}
}

func TestStreamGroupIteratorPropagatesActiveArmError(t *testing.T) {
	stream := newStreamGroupTestStream(1)
	want := errors.New("stream failed")
	stream.messages <- runtime.NewErrorMessage(want)
	iterator := NewStreamGroupValue([]runtime.Stream{stream}).(*StreamGroupValue).
		Iterate(runtime.Duration(time.Second)).(*StreamGroupIterator)

	if err := iterator.Next(context.Background()); !errors.Is(err, want) {
		t.Fatalf("expected active arm error, got %v", err)
	}
	if err := iterator.Close(); err != nil {
		t.Fatalf("close iterator: %v", err)
	}
}

func captureStreamGroupPanic(fn func()) (recovered any) {
	defer func() {
		recovered = recover()
	}()
	fn()

	return nil
}

// Arms are independent subscriptions. With the sequence panic, success,
// error, success every arm is closed once in declaration order, the panic is
// kept as a structured cleanup error, and a repeated close retries nothing.
func TestStreamGroupValueCloseAttemptsEveryArmAfterAPanic(t *testing.T) {
	payload, sentinel := errors.New("close panicked"), errors.New("close failed")
	arms := []*streamGroupTestStream{
		newStreamGroupTestStream(0),
		newStreamGroupTestStream(0),
		newStreamGroupTestStream(0),
		newStreamGroupTestStream(0),
	}
	arms[0].closePanic = payload
	arms[2].closeErr = sentinel

	group := NewStreamGroupValue([]runtime.Stream{arms[0], arms[1], arms[2], arms[3]}).(*StreamGroupValue)

	var err error

	if got := captureStreamGroupPanic(func() { err = group.Close() }); got != nil {
		t.Fatalf("arm close panic escaped the group: %v", got)
	}

	failures := err.(interface{ Unwrap() []error }).Unwrap()
	if len(failures) != 2 || failures[1] != sentinel {
		t.Fatalf("failures = %v, want the panic followed by the returned error", failures)
	}

	var cleanupPanic *runtime.CleanupPanic
	if !errors.As(failures[0], &cleanupPanic) || cleanupPanic.Payload != payload || len(cleanupPanic.Stack) == 0 {
		t.Fatalf("first failure = %v, want the structured cleanup panic", failures[0])
	}

	// The group and its iterator close the same arms. The failures belong to
	// the call that made the attempts; a later close has nothing to report.
	if err := group.Close(); err != nil {
		t.Fatalf("repeated close = %v, want nil", err)
	}

	for idx, arm := range arms {
		if got := arm.closeCount.Load(); got != 1 {
			t.Fatalf("arm %d closed %d times, want one", idx, got)
		}
	}
}
