package vm

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Mixed exhaustion (#1138): a fault joined with io.EOF is a failure for FOR,
// WAITFOR and timed WAITFOR alike, while every all-EOF shape ends normally.
func TestIterationPreservesFaultJoinedWithEOF(t *testing.T) {
	fault := errors.New("cursor read failed")
	for _, level := range optimizationLevels {
		t.Run(level.String(), func(t *testing.T) {
			for _, tc := range []struct {
				nextErr   error
				name      string
				wantFault bool
			}{
				{name: "joined", nextErr: errors.Join(io.EOF, fault), wantFault: true},
				{name: "joined reversed", nextErr: errors.Join(fault, io.EOF), wantFault: true},
				{name: "wrapped joined", nextErr: fmt.Errorf("outer: %w", errors.Join(io.EOF, fault)), wantFault: true},
				{name: "eof", nextErr: io.EOF, wantFault: false},
				{name: "wrapped eof", nextErr: fmt.Errorf("exhausted: %w", io.EOF), wantFault: false},
				{name: "joined eofs", nextErr: errors.Join(io.EOF, fmt.Errorf("exhausted: %w", io.EOF)), wantFault: false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					src := &eofCursorSource{nextErr: tc.nextErr}
					instance := mustNewVM(t, mustCompileAt(t, level, "RETURN (FOR item IN @src RETURN item)"))
					result, err := instance.Run(t.Context(), mustNewEnvironment(t, WithParam("src", src)))
					if tc.wantFault {
						if result != nil || !errors.Is(err, fault) || !errors.Is(err, io.EOF) {
							t.Fatalf("run = %v, %v; want the joined fault", result, err)
						}
					} else {
						if err != nil {
							t.Fatalf("run failed on exhaustion: %v", err)
						}

						list, ok := result.Root().(runtime.List)
						if !ok {
							t.Fatalf("root = %T %v, want a list", result.Root(), result.Root())
						}

						if length, err := list.Length(t.Context()); err != nil || length != 0 {
							t.Fatalf("root length = %d, %v; want an empty array", length, err)
						}

						if err := result.Close(); err != nil {
							t.Fatal(err)
						}
					}

					if err := instance.Close(); err != nil {
						t.Fatal(err)
					}

					if src.cursor.reads != 1 || src.cursor.closes != 1 {
						t.Fatalf("reads = %d, closes = %d; want one read and one release", src.cursor.reads, src.cursor.closes)
					}
				})
			}
		})
	}
}

func TestTimedIterationPreservesFaultJoinedWithEOF(t *testing.T) {
	fault := errors.New("subscription read failed")
	for _, level := range optimizationLevels {
		t.Run(level.String(), func(t *testing.T) {
			for _, query := range []string{
				`RETURN WAITFOR EVENT "tick" IN @src`,
				`RETURN WAITFOR EVENT "tick" IN @src TIMEOUT 1s ON TIMEOUT RETURN "timeout"`,
			} {
				for _, tc := range []struct {
					readErr   error
					name      string
					wantFault bool
				}{
					{name: "joined", readErr: errors.Join(io.EOF, fault), wantFault: true},
					{name: "wrapped eof", readErr: fmt.Errorf("exhausted: %w", io.EOF), wantFault: false},
				} {
					t.Run(query+"/"+tc.name, func(t *testing.T) {
						source := newStrictObservable(runtime.NewErrorMessage(tc.readErr))
						instance := mustNewVM(t, mustCompileAt(t, level, query))
						result, err := instance.Run(t.Context(), mustNewEnvironment(t, WithParam("src", source)))
						if tc.wantFault {
							if result != nil || !errors.Is(err, fault) {
								t.Fatalf("run = %v, %v; want the joined fault", result, err)
							}
						} else {
							if err != nil || result.Root() != runtime.None {
								t.Fatalf("run = %v, %v; want exhaustion", result, err)
							}

							if err := result.Close(); err != nil {
								t.Fatal(err)
							}
						}

						if err := instance.Close(); err != nil {
							t.Fatal(err)
						}

						if source.subscriptions != 1 || source.stream.closeCount() != 1 {
							t.Fatalf("subscriptions = %d, closes = %d", source.subscriptions, source.stream.closeCount())
						}
					})
				}
			}
		})
	}
}
