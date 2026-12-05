package runtime_test

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// closableList is a List family whose destinations hold an independent
// resource. The declaration is optional so both factory paths are observable.
type closableList struct {
	*runtime.Array
	appendErr   error
	appendPanic any
	closeErr    error
	closePanic  any
	newErr      error
	created     *closableList
	news        int
	closes      int
	declared    bool
}

func (l *closableList) New(ctx context.Context) (runtime.List, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	l.news++
	if l.newErr != nil {
		return nil, l.newErr
	}

	l.created = &closableList{Array: runtime.NewArray(0), appendErr: l.appendErr, appendPanic: l.appendPanic, closeErr: l.closeErr, closePanic: l.closePanic}

	return l.created, nil
}

func (l *closableList) Destination(context.Context) (runtime.DestinationGrant[runtime.List], error) {
	if l.declared {
		return runtime.ManagedDestination(l.New), nil
	}

	return runtime.PlainDestination(l.New), nil
}

func (l *closableList) Append(ctx context.Context, value runtime.Value) error {
	if l.appendPanic != nil {
		panic(l.appendPanic)
	}

	if l.appendErr != nil {
		return l.appendErr
	}

	return l.Array.Append(ctx, value)
}

func (l *closableList) Close() error {
	l.closes++
	if l.closePanic != nil {
		panic(l.closePanic)
	}

	return l.closeErr
}
