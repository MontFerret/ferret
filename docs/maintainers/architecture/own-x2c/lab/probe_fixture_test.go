package lab

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	watcher struct {
		context.Context
		lookups, done, errs int
	}
	loanView struct{ runtime.Iterator }
	scanView struct{ *traversal }
)

func (w *watcher) Value(k any) any {
	if _, ok := k.(key); ok {
		w.lookups++
	}

	return w.Context.Value(k)
}

func (w *watcher) Done() <-chan struct{} {
	w.done++

	return w.Context.Done()
}

func (w *watcher) Err() error {
	w.errs++

	return w.Context.Err()
}

func (s scanView) Iterate(ctx context.Context) (runtime.Iterator, error) {
	it, err := s.traversal.Iterate(ctx)
	if err != nil {
		return nil, err
	}

	return loanView{it}, nil
}
