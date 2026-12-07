package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// managedResultList is a query result backed by an independent acquisition.
type managedResultList struct {
	*runtime.Array
	handle *runtime.Acquisition
}

func (l *managedResultList) Acquisition() *runtime.Acquisition { return l.handle }
func (l *managedResultList) ResourceID() uint64                { return l.handle.ResourceID() }
func (l *managedResultList) Close() error                      { return l.handle.Close() }

// The managed default modifiers forward admission authority to the producer,
// never settle the returned list and keep a selected child usable until the
// publishing owner releases the list exactly once.
func TestManagedDefaultQueryModifiers(t *testing.T) {
	var _ runtime.ManagedQueryable = managedQueryable{}
	owner, err := ownership.NewExecution(2)
	if err != nil {
		t.Fatal(err)
	}
	releases := 0
	var result *managedResultList
	query := func(ctx runtime.CallContext, _ runtime.Query) (runtime.List, error) {
		result = &managedResultList{Array: runtime.NewArrayWith(runtime.Int(7), runtime.Int(8))}
		result.handle = runtime.NewAcquisition(func() error { releases++; return nil })
		if err := ctx.Adopt(result); err != nil {
			return nil, err
		}

		return result, nil
	}
	_, err = invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (runtime.Value, error) {
		first, err := runtime.DefaultQueryOneWith(call, runtime.Query{}, query)
		if err != nil || first != runtime.Int(7) {
			t.Fatalf("one = %v, %v", first, err)
		}

		if length, err := result.Length(call); err != nil || length != 2 || releases != 0 {
			t.Fatalf("selected child lost its backing: %d, %v, releases = %d", length, err, releases)
		}

		count, err := runtime.DefaultQueryCountWith(call, runtime.Query{}, func(ctx runtime.CallContext, q runtime.Query) (runtime.List, error) {
			return runtime.NewArrayWith(runtime.Int(1)), nil
		})
		if err != nil || count != 1 {
			t.Fatalf("count = %v, %v", count, err)
		}

		exists, err := runtime.DefaultQueryExistsWith(call, runtime.Query{}, func(runtime.CallContext, runtime.Query) (runtime.List, error) {
			return nil, nil
		})
		if err != nil || exists {
			t.Fatalf("exists = %v, %v", exists, err)
		}

		fault := errors.New("query failed")
		if _, err := runtime.DefaultQueryExistsWith(call, runtime.Query{}, func(runtime.CallContext, runtime.Query) (runtime.List, error) {
			return nil, fault
		}); !errors.Is(err, fault) {
			t.Fatalf("exists error = %v", err)
		}

		return runtime.None, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := runtime.DefaultQueryOneWith(runtime.NewDirectCallContext(t.Context()), runtime.Query{}, query); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatalf("direct context accepted a managed result: %v", err)
	}

	if err := owner.Drain(); err != nil || releases != 1 {
		t.Fatalf("drain = %v, releases = %d", err, releases)
	}
}

type managedQueryable struct{}

func (managedQueryable) Query(runtime.CallContext, runtime.Query) (runtime.List, error) {
	return nil, nil
}
func (managedQueryable) QueryOne(runtime.CallContext, runtime.Query) (runtime.Value, error) {
	return runtime.None, nil
}
func (managedQueryable) QueryCount(runtime.CallContext, runtime.Query) (runtime.Int, error) {
	return runtime.ZeroInt, nil
}
func (managedQueryable) QueryExists(runtime.CallContext, runtime.Query) (runtime.Boolean, error) {
	return runtime.False, nil
}

var _ = context.Background
