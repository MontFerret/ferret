package runtime_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestAcquisitionPublicGuard(t *testing.T) {
	var _ runtime.ManagedResource = (*runtime.Acquisition)(nil)

	for _, invalid := range []*runtime.Acquisition{nil, {}, runtime.NewAcquisition(nil)} {
		if invalid.ResourceID() != 0 || !errors.Is(invalid.Close(), runtime.ErrInvalidAcquisition) {
			t.Fatal("invalid handle accepted")
		}
	}

	want := errors.New("release failed")
	attempts := 0
	handle := runtime.NewAcquisition(func() error {
		attempts++
		return want
	})
	alias := *handle
	if alias.ResourceID() == 0 || alias.Acquisition().ResourceID() != handle.ResourceID() {
		t.Fatal("copy lost diagnostic identity")
	}

	if err := alias.Close(); err != want {
		t.Fatalf("producer close = %v", err)
	}

	if err := handle.Close(); err != nil || attempts != 1 {
		t.Fatalf("repeat close = %v, physical attempts = %d", err, attempts)
	}
}

func TestAcquisitionProducerPanic(t *testing.T) {
	payload := &struct{ label string }{"producer release"}
	handle := runtime.NewAcquisition(func() error { panic(payload) })

	var fault *runtime.CleanupPanic
	if err := handle.Close(); !errors.As(err, &fault) || fault.Payload != payload ||
		!bytes.Contains(fault.Stack, []byte("TestAcquisitionProducerPanic")) {
		t.Fatalf("missing original panic or release stack: %v", err)
	}

	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
}
