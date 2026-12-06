package vm

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// The staged managed group opener reserves before each arm, keeps every
// successfully opened arm accounted for when a later arm fails, and settles
// each exactly once.
func TestManagedStreamGroupOpensEachArmOnce(t *testing.T) {
	fault := errors.New("subscribe failed")
	payload := errors.New("subscribe panicked")
	descriptor := func(observable runtime.Observable) streamGroupDescriptor {
		return streamGroupDescriptor{observable: observable, eventName: runtime.String("tick")}
	}
	for _, tc := range []struct {
		wantErr   error
		wantPanic any
		arms      func() ([]*strictObservable, []streamGroupDescriptor)
		name      string
		capacity  int
	}{
		{name: "success", capacity: 3, arms: func() ([]*strictObservable, []streamGroupDescriptor) {
			a, b := newStrictObservable(), newStrictObservable()
			return []*strictObservable{a, b}, []streamGroupDescriptor{descriptor(a), descriptor(b)}
		}},
		{name: "later subscribe fails", capacity: 3, arms: func() ([]*strictObservable, []streamGroupDescriptor) {
			a, b := newStrictObservable(), newStrictObservable()
			b.subscribeErr = fault
			return []*strictObservable{a}, []streamGroupDescriptor{descriptor(a), descriptor(b)}
		}, wantErr: fault},
		{name: "budget exhausted", capacity: 1, arms: func() ([]*strictObservable, []streamGroupDescriptor) {
			a, b := newStrictObservable(), newStrictObservable()
			return []*strictObservable{a, b}, []streamGroupDescriptor{descriptor(a), descriptor(b)}
		}, wantErr: runtime.ErrAcquisitionLimit},
		{name: "later subscribe panics", capacity: 3, arms: func() ([]*strictObservable, []streamGroupDescriptor) {
			a := newStrictObservable()
			return []*strictObservable{a}, []streamGroupDescriptor{descriptor(a), descriptor(&panickingObservable{payload: payload})}
		}, wantPanic: payload},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, err := ownership.NewExecution(tc.capacity)
			if err != nil {
				t.Fatal(err)
			}
			sources, descriptors := tc.arms()
			var streams []runtime.OpenedStream
			_, err = invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (_ runtime.Value, err error) {
				defer func() {
					if recovered := recover(); recovered != nil {
						if recovered != tc.wantPanic {
							t.Fatalf("panic = %v", recovered)
						}
					}
				}()
				streams, err = openStreamGroup(call, call, descriptors)
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("open = %v, want %v", err, tc.wantErr)
				}

				if tc.wantErr == nil && tc.wantPanic == nil {
					if len(streams) != len(descriptors) {
						t.Fatalf("opened %d arms", len(streams))
					}

					for idx := range streams {
						if err := streams[idx].Close(); err != nil {
							t.Fatal(err)
						}
					}
				}

				return runtime.None, nil
			})
			if err != nil {
				t.Fatal(err)
			}

			for idx, source := range sources {
				wantSubscriptions := 1
				if tc.name == "budget exhausted" && idx == 1 {
					wantSubscriptions = 0
				}

				if source.subscriptions != wantSubscriptions || source.stream.closeCount() != wantSubscriptions {
					t.Fatalf("arm %d: subscriptions=%d closes=%d, want %d each", idx, source.subscriptions, source.stream.closeCount(), wantSubscriptions)
				}
			}

			if err := owner.Drain(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
