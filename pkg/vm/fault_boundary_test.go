package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type collidingFaultMethod struct{}

func (collidingFaultMethod) Close() error           { return nil }
func (collidingFaultMethod) TakeFault() (any, bool) { panic("unexpected host accessor") }

func TestFaultMethodCollision(t *testing.T) {
	r := newResult(runtime.None)
	r.AdoptCloser(collidingFaultMethod{})
	attempts := 0
	r.AdoptCloser(runtime.NewAcquisition(func() error { attempts++; return nil }))
	var payload any
	func() { defer func() { payload = recover() }(); _ = r.Close() }()
	if payload != nil || attempts != 1 {
		t.Fatalf("panic=%v, later callback attempts=%d", payload, attempts)
	}
}

func TestCancellationCause(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	fault := errors.New("cancel cause")
	cancel(fault)
	instance, err := New(newPoolTestProgram())
	if err != nil {
		t.Fatal(err)
	}
	defer instance.Close()
	_, err = instance.Run(ctx, nil)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, fault) {
		t.Fatalf("run error: %v", err)
	}
}
