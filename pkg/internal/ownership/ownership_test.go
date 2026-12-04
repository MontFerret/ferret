package ownership_test

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	resourceView struct {
		handle *runtime.Acquisition
		id     uint64
	}
	sliceView struct {
		resourceView
		values []int
	}
	floatView struct {
		resourceView
		value float64
	}
	panicAccessors struct{}
)

func (v resourceView) ResourceID() uint64                 { return v.id }
func (v resourceView) Acquisition() *runtime.Acquisition  { return v.handle }
func (resourceView) Close() error                         { panic("wrapper is not the release action") }
func (*panicAccessors) ResourceID() uint64                { panic("unexpected ID inspection") }
func (*panicAccessors) Acquisition() *runtime.Acquisition { panic("unexpected handle inspection") }
func (*panicAccessors) Close() error                      { panic("unexpected wrapper close") }

func execution(t testing.TB, capacity int) ownership.Owner {
	t.Helper()
	o, err := ownership.NewExecution(capacity)
	check(t, err, nil)

	return o
}

func check(t testing.TB, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func reserve(t testing.TB, p ownership.Permit) ownership.Reservation {
	t.Helper()
	r, err := p.Reserve()
	check(t, err, nil)

	return r
}

func expectFull(t testing.TB, p ownership.Permit) {
	t.Helper()
	_, err := p.Reserve()
	check(t, err, ownership.ErrLimit)
}

func TestCanonicalViewsAndIndependentLeases(t *testing.T) {
	o := execution(t, 2)
	p := o.Permit()
	var releases []string
	lease := func(name string) *runtime.Acquisition {
		return runtime.NewAcquisition(func() error {
			releases = append(releases, name)
			return nil
		})
	}
	first, second := lease("first"), lease("second")
	alias := *first
	view := resourceView{&alias, first.ResourceID()}
	check(t, p.Adopt(sliceView{view, []int{1}}), nil)
	check(t, p.Adopt(second), nil)
	check(t, p.Adopt(floatView{view, math.NaN()}), nil)
	check(t, o.Permit().Adopt(&alias), nil)
	expectFull(t, p)
	check(t, alias.Close(), runtime.ErrAcquisitionOwned)

	foreign := execution(t, 1)
	check(t, foreign.Permit().Adopt(first), ownership.ErrOwned)
	check(t, foreign.Settle(first), ownership.ErrOwned)
	check(t, foreign.Drain(), nil)
	if len(releases) != 0 {
		t.Fatalf("rejection or borrow closed a lease: %v", releases)
	}

	check(t, o.Settle(second), nil)
	if !slices.Equal(releases, []string{"second"}) {
		t.Fatalf("independent release = %v", releases)
	}

	check(t, p.Adopt(second), ownership.ErrSettled)
	check(t, o.Drain(), nil)
	check(t, alias.Close(), nil)
	if !slices.Equal(releases, []string{"second", "first"}) {
		t.Fatalf("release order = %v", releases)
	}
}

func TestInvalidAdmissionAndRevocationPrecedence(t *testing.T) {
	o := execution(t, 1)
	p := o.Permit()
	attempts := 0
	h := runtime.NewAcquisition(func() error { attempts++; return nil })
	var typedNil *panicAccessors

	for _, v := range []runtime.ManagedResource{
		nil, typedNil, (*runtime.Acquisition)(nil), &runtime.Acquisition{}, runtime.NewAcquisition(nil),
		resourceView{nil, 10}, resourceView{h, 0}, resourceView{h, h.ResourceID() + 1},
	} {
		if _, ok := ownership.IdentityOf(v); ok {
			t.Fatalf("invalid %T produced a tracking identity", v)
		}
		check(t, p.Adopt(v), ownership.ErrInvalid)
	}

	check(t, reserve(t, p).Cancel(), nil)
	p.Revoke()
	check(t, p.Adopt(&panicAccessors{}), ownership.ErrUnavailable)
	check(t, o.Drain(), nil)
	if attempts != 0 {
		t.Fatalf("malformed or rejected offer released %d times", attempts)
	}

	check(t, h.Close(), nil)
	if attempts != 1 {
		t.Fatalf("producer lost rollback authority: %d", attempts)
	}
}

func TestPrivatePublicationAndDetachedResult(t *testing.T) {
	o := execution(t, 3)
	child, err := o.Private()
	check(t, err, nil)
	old := o.Permit()
	var releases []string
	makeHandle := func(label string) *runtime.Acquisition {
		return runtime.NewAcquisition(func() error { releases = append(releases, label); return nil })
	}
	a, b, c := makeHandle("a"), makeHandle("b"), makeHandle("c")
	check(t, child.Permit().Adopt(a), nil)
	check(t, old.Adopt(b), nil)
	check(t, child.Publish(b), ownership.ErrOwned)
	check(t, o.Settle(a), ownership.ErrOwned)
	check(t, child.Publish(a), nil)
	check(t, child.Settle(a), ownership.ErrOwned)
	check(t, child.Drain(), nil)

	result, err := o.Handoff()
	check(t, err, nil)
	check(t, old.Adopt(&panicAccessors{}), ownership.ErrUnavailable)
	check(t, o.Settle(b), ownership.ErrUnavailable)
	check(t, o.Drain(), nil)
	if len(releases) != 0 {
		t.Fatalf("stale credentials released %v", releases)
	}

	work, err := result.Private()
	check(t, err, nil)
	check(t, work.Permit().Adopt(c), nil)
	check(t, work.Publish(c), nil)
	check(t, work.Drain(), nil)
	expectFull(t, result.Permit())
	check(t, result.Permit().Adopt(b), nil)
	check(t, result.Drain(), nil)
	if !slices.Equal(releases, []string{"c", "a", "b"}) {
		t.Fatalf("detached result order = %v", releases)
	}
}

func TestDrainAttemptsEveryReleaseInOrder(t *testing.T) {
	o := execution(t, 5)
	p := o.Permit()
	first, last := errors.New("first error"), errors.New("last error")
	payload := errors.New("panic payload")
	var order []int
	var handles [5]*runtime.Acquisition

	for i := range handles {
		handles[i] = runtime.NewAcquisition(func() error {
			order = append(order, i)
			switch i {
			case 4:
				check(t, o.Settle(handles[i]), nil)
				check(t, handles[i].Close(), nil)
				check(t, p.Adopt(&panicAccessors{}), ownership.ErrUnavailable)
				return first
			case 2:
				panic(payload)
			case 0:
				return last
			default:
				return nil
			}
		})
		check(t, p.Adopt(handles[i]), nil)
	}

	check(t, o.Settle(handles[1]), nil)
	check(t, o.Settle(handles[1]), nil)
	err := o.Drain()
	for _, want := range []error{first, payload, last} {
		check(t, err, want)
	}
	joined := err.(interface{ Unwrap() []error }).Unwrap()
	var fault *runtime.CleanupPanic
	if len(joined) != 3 || joined[0] != first || joined[2] != last ||
		!errors.As(joined[1], &fault) || fault.Payload != payload ||
		!bytes.Contains(fault.Stack, []byte("TestDrainAttemptsEveryReleaseInOrder")) {
		t.Fatalf("ordered cleanup errors = %#v", joined)
	}

	check(t, o.Drain(), nil)
	if !slices.Equal(order, []int{1, 4, 3, 2, 0}) {
		t.Fatalf("physical attempts = %v", order)
	}
}

type changingIDView struct {
	replace func()
	resourceView
}

func (v changingIDView) ResourceID() uint64 {
	v.replace()

	return v.id
}

func TestMalformedAccessorCannotReplaceValidatedGrant(t *testing.T) {
	for _, change := range []string{"clear", "replace"} {
		t.Run(change, func(t *testing.T) {
			o := execution(t, 1)
			var attempts [2]int
			first := runtime.NewAcquisition(func() error { attempts[0]++; return nil })
			other := runtime.NewAcquisition(func() error { attempts[1]++; return nil })
			exposed := *first
			view := changingIDView{
				resourceView: resourceView{handle: &exposed, id: exposed.ResourceID()},
				replace: func() {
					exposed = runtime.Acquisition{}
					if change == "replace" {
						exposed = *other
					}
				},
			}
			check(t, o.Permit().Adopt(view), ownership.ErrInvalid)
			check(t, reserve(t, o.Permit()).Cancel(), nil)
			check(t, o.Drain(), nil)
			if attempts != [2]int{} {
				t.Fatalf("rejection released %v", attempts)
			}
			check(t, first.Close(), nil)
			check(t, other.Close(), nil)
			if attempts != [2]int{1, 1} {
				t.Fatalf("producer release attempts = %v", attempts)
			}
		})
	}
}
