package materialization_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/materialization"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func execution(t testing.TB, limit int) ownership.Owner {
	t.Helper()
	o, err := ownership.NewExecution(limit)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestMaterializerAdmission(t *testing.T) {
	for _, outcome := range []string{"success", "error", "panic"} {
		t.Run(outcome, func(t *testing.T) {
			var events []string
			open := func(name string) *runtime.Acquisition {
				events = append(events, "open "+name)
				return runtime.NewAcquisition(func() error { events = append(events, "close "+name); return nil })
			}
			owner := execution(t, 2)
			inherited := open("inherited")
			if err := owner.Permit().Adopt(inherited); err != nil {
				t.Fatal(err)
			}
			root := runtime.NewArrayWith(runtime.Int(4))
			result, err := materialization.Detach(root, owner)
			if err != nil {
				t.Fatal(err)
			}
			defer result.Close()
			alias := *result
			if alias.Root() != root {
				t.Fatal("detached root changed")
			}
			var retained runtime.CallContext
			var caught any
			var answer int
			failure := errors.New("materializer")
			func() {
				defer func() { caught = recover() }()
				answer, err = materialization.Materialize(t.Context(), result, func(call runtime.CallContext, v runtime.Value) (int, error) {
					retained = call
					if v != root {
						t.Fatal("wrong root")
					}
					if err := call.Adopt(inherited); err != nil {
						t.Fatal(err)
					}
					handle, err := sdk.AcquireManaged(call, func() (*runtime.Acquisition, error) { return open("materializer"), nil })
					if err != nil {
						t.Fatal(err)
					}
					if err := alias.Adopt(handle); err != nil {
						t.Fatal(err)
					}
					if err := handle.Close(); !errors.Is(err, runtime.ErrAcquisitionOwned) {
						t.Fatalf("unregistered output: %v", err)
					}
					_, err = sdk.AcquireManaged(call, func() (*runtime.Acquisition, error) { t.Fatal("over-budget factory ran"); return nil, nil })
					if !errors.Is(err, runtime.ErrAcquisitionLimit) {
						t.Fatal(err)
					}
					switch outcome {
					case "panic":
						panic(failure)
					case "error":
						return 31, failure
					}
					return 31, nil
				})
			}()
			switch outcome {
			case "success":
				if err != nil || answer != 31 || caught != nil {
					t.Fatalf("value %v error %v panic %v", answer, err, caught)
				}
			case "error":
				if !errors.Is(err, failure) || answer != 0 || caught != nil {
					t.Fatalf("value %v error %v panic %v", answer, err, caught)
				}
			case "panic":
				if caught != failure {
					t.Fatalf("panic %v", caught)
				}
			}
			if err := retained.Adopt(inherited); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
				t.Fatal(err)
			}
			if _, err := sdk.AcquireManaged(retained, func() (*runtime.Acquisition, error) { t.Fatal("revoked factory ran"); return nil, nil }); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
				t.Fatal(err)
			}
			if _, err := materialization.Materialize(t.Context(), &alias, func(runtime.CallContext, runtime.Value) (int, error) { t.Fatal("second conversion ran"); return 0, nil }); !errors.Is(err, runtime.ErrInvalidOperation) {
				t.Fatal(err)
			}
			if !slices.Equal(events, []string{"open inherited", "open materializer"}) {
				t.Fatal(events)
			}
			if err := alias.Close(); err != nil {
				t.Fatal(err)
			}
			if err := result.Close(); err != nil {
				t.Fatal(err)
			}
			if result.Root() != runtime.None || !slices.Equal(events, []string{"open inherited", "open materializer", "close materializer", "close inherited"}) {
				t.Fatal(events)
			}
		})
	}
}

func TestResultAdmissionBoundaries(t *testing.T) {
	foreignOwner := execution(t, 1)
	var closed int
	foreign := runtime.NewAcquisition(func() error { closed++; return nil })
	if err := foreignOwner.Permit().Adopt(foreign); err != nil {
		t.Fatal(err)
	}
	r, err := materialization.Detach(nil, execution(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Adopt(foreign); !errors.Is(err, runtime.ErrAcquisitionOwned) || closed != 0 {
		t.Fatalf("foreign: %v closes %d", err, closed)
	}
	if err := foreignOwner.Drain(); err != nil {
		t.Fatal(err)
	}
	if err := r.Adopt(foreign); !errors.Is(err, runtime.ErrAcquisitionSettled) || closed != 1 {
		t.Fatalf("settled: %v closes %d", err, closed)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []*materialization.Result{nil, {}, r} {
		if err := invalid.Adopt(foreign); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatal(err)
		}
		if _, err := materialization.Materialize(t.Context(), invalid, func(runtime.CallContext, runtime.Value) (int, error) {
			t.Fatal("invalid result invoked callback")
			return 0, nil
		}); !errors.Is(err, runtime.ErrInvalidOperation) {
			t.Fatal(err)
		}
	}
}

func TestOverlappingDetachedResults(t *testing.T) {
	var releases [2]int
	var results [2]*materialization.Result
	for i := range results {
		owner := execution(t, 1)
		handle := runtime.NewAcquisition(func() error { releases[i]++; return nil })
		if err := owner.Permit().Adopt(handle); err != nil {
			t.Fatal(err)
		}
		root := runtime.NewArrayWith(runtime.NewInt(i))
		r, err := materialization.Detach(root, owner)
		if err != nil {
			t.Fatal(err)
		}
		if err := owner.Drain(); err != nil {
			t.Fatal(err)
		}
		results[i] = r
	}
	if err := results[1].Close(); err != nil {
		t.Fatal(err)
	}
	value, err := materialization.Materialize(t.Context(), results[0], func(_ runtime.CallContext, v runtime.Value) (runtime.Value, error) {
		return v.(runtime.List).At(t.Context(), 0)
	})
	if err != nil || value != runtime.Int(0) || releases != [2]int{0, 1} {
		t.Fatalf("root %v, err %v, releases %v", value, err, releases)
	}
	if err := results[0].Close(); err != nil || releases != [2]int{1, 1} {
		t.Fatalf("close %v, releases %v", err, releases)
	}
}

func TestLateMaterializerFactoryRollsBack(t *testing.T) {
	r, err := materialization.Detach(runtime.Int(1), execution(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	running, finish := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	var released int
	_, err = materialization.Materialize(t.Context(), r, func(call runtime.CallContext, _ runtime.Value) (int, error) {
		// Exercise a worker that violated the join contract. Revocation must
		// still deny publication and hold capacity until its rollback finishes.
		go func() {
			_, err := sdk.AcquireManaged(call, func() (*runtime.Acquisition, error) {
				close(running)
				<-finish
				return runtime.NewAcquisition(func() error { released++; return nil }), nil
			})
			done <- err
		}()
		<-running
		return 1, nil
	})
	fresh := runtime.NewAcquisition(func() error { return nil })
	capacityErr := r.Adopt(fresh)
	close(finish)
	workerErr := <-done
	if err != nil || !errors.Is(capacityErr, runtime.ErrAcquisitionLimit) || !errors.Is(workerErr, runtime.ErrOwnershipUnavailable) || released != 1 {
		t.Fatalf("materialize %v capacity %v worker %v releases %d", err, capacityErr, workerErr, released)
	}
	if err := r.Adopt(fresh); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
}
