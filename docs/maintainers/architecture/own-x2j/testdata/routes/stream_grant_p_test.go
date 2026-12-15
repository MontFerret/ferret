package vm_test

import (
	"context"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
)

var _ r.StreamProvider = (*jWait)(nil)

func (w *jWait) StreamGrant(_ context.Context, sub r.Subscription) (r.StreamGrant, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.grants++
	if w.mode == "loan" {
		return r.BorrowedStream(w.loan), nil
	}
	return r.FreshStream(func(c context.Context) (r.Stream, error) { return w.Subscribe(c, sub) }), nil
}
