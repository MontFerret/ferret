package sdk

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Standalone gives a direct Go caller an independent, finite owner. The
// caller must end the scope after the last use of any published view.
func Standalone(parent context.Context, limit int) (context.Context, func() error, error) {
	if parent == nil {
		return nil, nil, runtime.ErrInvalidArgument
	}

	owner, err := ownership.NewExecution(limit)
	if err != nil {
		return nil, nil, err
	}

	ctx, permit := invocation.Bind(parent, owner, nil)

	return ctx, func() error {
		permit.Seal()

		return owner.Drain()
	}, nil
}

// WithPrivate runs one operation on the enclosing account. Acquisitions made
// with the supplied context are temporary and must never escape fn. Their
// cleanup faults go to the operation's reporter, preserving fn's outcome.
// In a managed VM call, shared traversal helpers such as runtime.ForEach
// isolate their callbacks from the operation's SDK authority.
func WithPrivate(ctx context.Context, fn func(context.Context) error) error {
	permit, reporter, err := invocation.Authority(ctx)
	if err != nil {
		return err
	}

	owner, err := permit.Private()
	if err != nil {
		return admissionError(err)
	}

	defer func() { reporter.Notify(owner.Drain()) }()

	if fn == nil {
		return runtime.ErrInvalidArgument
	}

	if err := ownership.Cancellation(ctx); err != nil {
		return err
	}

	private, inner := invocation.BindPrivate(ctx, owner, reporter)
	defer inner.Seal()

	return ownership.WithCancellationCause(ctx, fn(private))
}
