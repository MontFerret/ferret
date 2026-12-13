package lab

import "context"

func Root(parent context.Context) (context.Context, func() error) {
	ctx, r := begin(parent, 256, nil, nil)
	return ctx, func() error { return finish(ctx, r) }
}

func Empty(parent context.Context, fn func(context.Context) error) {
	ctx, r := begin(parent, 256, nil, nil)
	if e := fn(ctx); e != nil {
		panic(e)
	}
	if e := finish(ctx, r); e != nil {
		panic(e)
	}
}
