package lab

import "context"

// Convert lends fresh authority for one terminal conversion, even on failure.
func (r *Result) Convert(parent context.Context, fn func(context.Context) error) (err error) {
	if r.closed || r.attempted {
		return ErrExpired
	}

	r.attempted, r.converting = true, true
	ctx, region := begin(parent, r.limit, r.book, r.report)
	defer func() {
		cleanup := finish(ctx, region)
		r.book = region.root.book
		r.converting = false
		if p := recover(); p != nil {
			reportFault(r.report, cleanup)
			panic(p)
		}

		err = combine(err, cleanup)
	}()

	return fn(ctx)
}

// Close invalidates before draining. Repeated close is inert.
func (r *Result) Close() error {
	if r.converting {
		return ErrBusy
	}

	if r.closed {
		return nil
	}

	r.closed = true
	b := r.book
	r.book, r.report = nil, nil
	if b == nil {
		return nil
	}

	return drain(&execution{book: b}, &b.live)
}
