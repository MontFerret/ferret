package probes

import (
	"errors"
	"os"
	"testing"

	"go.starlark.net/starlark"
)

type (
	// The guest sees an opaque, unhashable value. Only the host observes the
	// file and its close count.
	label  string
	handle struct {
		label
		file   *os.File
		closes int
	}
)

func openHandle(t *testing.T) *handle {
	t.Helper()

	file, err := os.Open("go.mod")
	if err != nil {
		t.Fatal(err)
	}

	h := &handle{label: "handle", file: file}
	t.Cleanup(func() {
		if h.closes == 0 {
			_ = h.Close()
		}
	})

	return h
}

func (h *handle) Close() error {
	h.closes++

	return h.file.Close()
}

func (v label) String() string        { return string(v) }
func (v label) Type() string          { return "opaque" }
func (v label) Freeze()               {}
func (v label) Truth() starlark.Bool  { return starlark.True }
func (v label) Hash() (uint32, error) { return 0, errors.New("opaque value is unhashable") }

func (h *handle) checkOpen(t *testing.T) {
	t.Helper()

	if h.closes != 0 {
		t.Fatalf("unexpected close count %d", h.closes)
	}

	if _, err := h.file.Stat(); err != nil {
		t.Fatal(err)
	}
}

func (h *handle) dispose(t *testing.T) {
	t.Helper()

	if err := h.Close(); err != nil {
		t.Fatal(err)
	}

	if h.closes != 1 {
		t.Fatalf("expected one close, got %d", h.closes)
	}
}
