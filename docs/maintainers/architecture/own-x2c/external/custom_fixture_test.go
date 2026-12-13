package other

import (
	"context"

	lab "example.org/ownx2c"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Ferret and lab have no dependency on this capability.
type (
	catalog interface {
		Resolve(context.Context, runtime.Int) (runtime.Value, error)
	}
	provider struct {
		loan           *application
		starts, closes int
	}
	application struct {
		runtime.Value
		closes int
	}
)

func (a *application) Close() error { a.closes++; return nil }

func (p *provider) Resolve(ctx context.Context, n runtime.Int) (runtime.Value, error) {
	if n == 0 {
		return p.loan, nil
	}

	return lab.Acquire(ctx, func(context.Context) (runtime.Value, func() error, error) {
		p.starts++

		return runtime.String("fresh"), func() error { p.closes++; return nil }, nil
	})
}
