package invocation_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	probe struct {
		runtime.ManagedResource
		id func() uint64
	}
	pretendContext struct{ context.Context }

	borrowedValue struct {
		runtime.Value
		runtime.ManagedResource
	}

	uninspectable struct{ runtime.ManagedResource }
)

func (uninspectable) Acquisition() *runtime.Acquisition { panic("inspected rejected resource") }

func (p *probe) ResourceID() uint64                        { return p.id() }
func (pretendContext) Adopt(runtime.ManagedResource) error { return nil }

func execution(t *testing.T, slots int) ownership.Owner {
	t.Helper()
	owner, err := ownership.NewExecution(slots)
	check(t, err, nil)
	t.Cleanup(func() { check(t, owner.Drain(), nil) })
	return owner
}

func check(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want %v", got, want)
	}
}

func TestInvocationLifetime(t *testing.T) {
	for _, outcome := range []string{"return", "error", "panic"} {
		t.Run(outcome, func(t *testing.T) {
			owner := execution(t, 1)
			fault := errors.New("callback failed")
			releases := 0
			handle := runtime.NewAcquisition(func() error { releases++; return nil })
			var saved runtime.CallContext
			var payload any
			func() {
				defer func() {
					payload = recover()
					check(t, saved.Adopt(nil), runtime.ErrOwnershipUnavailable)
				}()
				value, err := invocation.Invoke(t.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
					saved = ctx
					check(t, ctx.Adopt(handle), nil)
					switch outcome {
					case "error":
						return runtime.True, fault
					case "panic":
						panic(fault)
					default:
						return runtime.True, nil
					}
				})
				if value != runtime.True {
					t.Fatalf("value = %v", value)
				}
				if outcome == "error" {
					check(t, err, fault)
				} else {
					check(t, err, nil)
				}
			}()
			if (outcome == "panic" && payload != fault) || (outcome != "panic" && payload != nil) {
				t.Fatalf("panic = %v", payload)
			}

			// Recovery or retry shares execution ownership and gets a new grant.
			_, err := invocation.Invoke(t.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
				check(t, saved.Adopt(nil), runtime.ErrOwnershipUnavailable)
				check(t, ctx.Adopt(handle), nil)
				check(t, handle.Close(), runtime.ErrAcquisitionOwned)
				return runtime.None, nil
			})
			check(t, err, nil)
			if releases != 0 {
				t.Fatal("callback completion released the acquisition")
			}
			check(t, owner.Drain(), nil)
			check(t, owner.Drain(), nil)
			if releases != 1 {
				t.Fatalf("release attempts = %d", releases)
			}
		})
	}
}

func TestCallContextParentAndAuthority(t *testing.T) {
	type key struct{}
	parent, stop := context.WithTimeout(context.WithValue(t.Context(), key{}, 17), time.Hour)
	defer stop()
	parent, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	cause := errors.New("I/O canceled")
	owner := execution(t, 1)
	var saved runtime.CallContext
	_, err := invocation.Invoke(parent, owner, func(ctx runtime.CallContext) (runtime.Value, error) {
		saved = ctx
		when, ok := ctx.Deadline()
		parentWhen, _ := parent.Deadline()
		if !ok || !when.Equal(parentWhen) || ctx.Done() != parent.Done() || ctx.Value(key{}) != 17 || ctx.Err() != nil {
			t.Fatal("parent context changed")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.org", nil)
		check(t, err, nil)
		child, end := context.WithCancel(req.Context())
		defer end()
		handle := runtime.NewAcquisition(func() error { return nil })
		for _, direct := range []runtime.CallContext{pretendContext{parent}, runtime.NewDirectCallContext(ctx), runtime.NewDirectCallContext(child)} {
			_, err := invocation.Reserve(direct)
			check(t, err, runtime.ErrOwnershipUnavailable)
		}
		check(t, (pretendContext{parent}).Adopt(handle), nil)
		check(t, handle.Close(), nil)

		cancel(cause)
		if ctx.Err() != context.Canceled || context.Cause(ctx) != cause || context.Cause(child) != cause {
			t.Fatal("cancellation or cause lost")
		}
		_, reservationErr := invocation.Reserve(ctx)
		for _, err := range []error{ctx.Adopt(uninspectable{}), reservationErr} {
			check(t, err, context.Canceled)
			check(t, err, cause)
		}
		return runtime.None, nil
	})
	check(t, err, nil)
	check(t, saved.Adopt(uninspectable{}), runtime.ErrOwnershipUnavailable)
}

func TestScopedAdoptionIdentity(t *testing.T) {
	owner, other := execution(t, 1), execution(t, 1)
	releases := 0
	fresh := func() *runtime.Acquisition {
		return runtime.NewAcquisition(func() error { releases++; return nil })
	}
	handle, foreign, rejected, settled := fresh(), fresh(), fresh(), fresh()
	check(t, other.Permit().Adopt(foreign), nil)
	check(t, settled.Close(), nil)
	_, err := invocation.Invoke(t.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
		var typedNil *probe
		for _, invalid := range []runtime.ManagedResource{nil, typedNil, new(runtime.Acquisition), &probe{handle, func() uint64 { return 0 }}} {
			check(t, ctx.Adopt(invalid), runtime.ErrInvalidAcquisition)
		}
		view := *handle
		id := view.ResourceID()
		check(t, ctx.Adopt(&probe{&view, func() uint64 { view = *rejected; return id }}), runtime.ErrInvalidAcquisition)
		check(t, ctx.Adopt(handle), nil)
		alias := *handle
		check(t, ctx.Adopt(&alias), nil)
		check(t, ctx.Adopt(foreign), runtime.ErrAcquisitionOwned)
		check(t, ctx.Adopt(settled), runtime.ErrAcquisitionSettled)
		check(t, ctx.Adopt(rejected), runtime.ErrAcquisitionLimit)
		return runtime.None, nil
	})
	check(t, err, nil)
	check(t, rejected.Close(), nil)
	check(t, owner.Drain(), nil)
	check(t, foreign.Close(), runtime.ErrAcquisitionOwned)
	check(t, other.Drain(), nil)
	if releases != 4 {
		t.Fatalf("release attempts = %d", releases)
	}
}

func TestBorrowedManagedReturn(t *testing.T) {
	owner := execution(t, 1)
	releases := 0
	loan := &borrowedValue{runtime.String("loan"), runtime.NewAcquisition(func() error { releases++; return nil })}
	value, err := invocation.Invoke(t.Context(), owner, func(runtime.CallContext) (runtime.Value, error) { return loan, nil })
	check(t, err, nil)
	check(t, owner.Drain(), nil)
	if value != loan || releases != 0 {
		t.Fatalf("borrowed return = %v, releases = %d", value, releases)
	}
	check(t, loan.Close(), nil)
	if releases != 1 {
		t.Fatalf("producer releases = %d", releases)
	}
}

func TestDeadlineBeforeResourceInspection(t *testing.T) {
	cause := errors.New("request deadline")
	parent, end := context.WithDeadlineCause(t.Context(), time.Unix(0, 0), cause)
	defer end()
	_, err := invocation.Invoke(parent, execution(t, 1), func(ctx runtime.CallContext) (runtime.Value, error) {
		err := ctx.Adopt(uninspectable{})
		check(t, err, context.DeadlineExceeded)
		check(t, err, cause)
		return runtime.None, nil
	})
	check(t, err, nil)
}

// Only the concrete issued context carries the reservation capability. Deriving
// a Go context from it, or wrapping a parent in a direct context, cannot
// recover that authority.
func TestIssuedAuthorityIsNotPromotedThroughDerivedContexts(t *testing.T) {
	owner := execution(t, 1)
	_, err := invocation.Invoke(t.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
		ticket, err := invocation.Reserve(ctx)
		check(t, err, nil)
		check(t, ticket.Cancel(), nil)

		derived := pretendContext{context.WithValue(ctx, struct{}{}, "value")}
		if _, err := invocation.Reserve(derived); err != runtime.ErrOwnershipUnavailable {
			t.Fatalf("derived context reserved: %v", err)
		}

		if _, err := invocation.Reserve(runtime.NewDirectCallContext(ctx)); err != runtime.ErrOwnershipUnavailable {
			t.Fatalf("direct context reserved: %v", err)
		}

		if invocation.SameAuthority(ctx, derived) || !invocation.SameAuthority(ctx, ctx) {
			t.Fatal("authority comparison follows derived contexts")
		}

		return runtime.None, nil
	})
	check(t, err, nil)
}

// An issued call context marks itself and everything derived from it as
// descending from managed authority, so an operation that lost the capability
// is not mistaken for a standalone Go call. The marker follows standard
// derivation, survives revocation, is hidden by a direct call context, and
// grants nothing: only the concrete issued context reserves.
func TestCallContextMarksManagedOriginWithoutAuthority(t *testing.T) {
	type key struct{}
	plain := context.WithValue(t.Context(), key{}, "parent")
	if ownership.DerivesFromManaged(plain) || ownership.DerivesFromManaged(runtime.NewDirectCallContext(plain)) {
		t.Fatal("an unmanaged context reports managed origin")
	}

	hooked := &hookParent{Context: plain, done: make(chan struct{})}
	for name, parent := range map[string]context.Context{"plain parent": plain, "parent with AfterFunc": hooked} {
		t.Run(name, func(t *testing.T) {
			var retained []context.Context
			_, err := invocation.Invoke(parent, execution(t, 1), func(ctx runtime.CallContext) (runtime.Value, error) {
				if ctx.Value(key{}) != "parent" {
					t.Fatal("call context lost its parent's values")
				}

				cancelable, cancel := context.WithCancel(ctx)
				defer cancel()

				timed, end := context.WithTimeout(ctx, time.Hour)
				defer end()

				retained = []context.Context{
					ctx,
					context.WithValue(ctx, key{}, "derived"),
					cancelable,
					timed,
					context.WithoutCancel(ctx),
					pretendContext{context.WithValue(ctx, key{}, "third party")},
				}
				for idx, derived := range retained {
					if !ownership.DerivesFromManaged(derived) {
						t.Fatalf("derivation %d hides its managed origin", idx)
					}

					if idx == 0 {
						continue
					}

					if invocation.SameAuthority(ctx, derived) {
						t.Fatalf("derivation %d shares authority through the marker", idx)
					}

					if call, ok := derived.(runtime.CallContext); ok {
						if _, err := invocation.Reserve(call); err != runtime.ErrOwnershipUnavailable {
							t.Fatalf("derivation %d reserved through the marker: %v", idx, err)
						}
					}
				}

				// A direct call context is the declared standalone boundary,
				// for itself and for everything derived beneath it.
				direct := runtime.NewDirectCallContext(ctx)
				beneath := context.WithValue(direct, key{}, "beneath")
				if ownership.DerivesFromManaged(direct) || ownership.DerivesFromManaged(beneath) {
					t.Fatal("direct call context exposes its parent's managed origin")
				}

				if direct.Value(key{}) != "parent" || beneath.Value(key{}) != "beneath" || direct.Done() != ctx.Done() {
					t.Fatal("direct call context lost its parent's values or cancellation")
				}

				return runtime.None, nil
			})
			check(t, err, nil)

			for idx, stale := range retained {
				if !ownership.DerivesFromManaged(stale) {
					t.Fatalf("derivation %d forgot its managed origin after revocation", idx)
				}
			}
		})
	}
}
