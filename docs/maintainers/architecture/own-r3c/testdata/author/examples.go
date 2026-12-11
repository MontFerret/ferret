package author

import (
	"context"
	"io"

	host "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// Local needs no new interface or registration.
	Local struct{ runtime.Int }
	// Remote borrows its parent and requires admission for a fresh child lease.
	Remote struct {
		runtime.Int
		Parent runtime.Value
		Child  host.Factory
	}

	// Children reads a stable row per step, with no cursor obligation.
	Children struct {
		Nodes []runtime.KeyReadable
		pos   int
	}
)

func (v Local) Get(context.Context, runtime.Value) (runtime.Value, error) { return v.Int, nil }

func (v Remote) Get(_ context.Context, k runtime.Value) (runtime.Value, error) {
	if k == runtime.String("parentElement") {
		return v.Parent, nil
	}

	return nil, runtime.ErrOwnershipUnavailable
}

func (v Remote) GetStep(ctx context.Context, k runtime.Value) (Step[runtime.Value], error) {
	if k != runtime.String("child") {
		x, err := v.Get(ctx, k)

		return Now(x), err
	}

	return Later[runtime.Value](host.Fresh(v.Child).Run), nil
}

func (c *Children) Next(context.Context) (runtime.Value, runtime.Value, error) {
	return nil, nil, runtime.ErrOwnershipUnavailable
}

func (c *Children) NextStep(ctx context.Context) (Step[Row], error) {
	i := c.pos
	if i == len(c.Nodes) {
		return Step[Row]{}, io.EOF
	}

	item, err := Read(ctx, c.Nodes[i], runtime.String("child"))
	if err != nil {
		return Step[Row]{}, err
	}

	if v, ok := item.Immediate(); ok {
		c.pos++

		return Now(Row{v, runtime.Int(i)}), nil
	}

	return Later(func(ctx context.Context, s host.Scope) (Row, error) {
		if c.pos != i {
			return Row{}, runtime.ErrInvalidOperation
		}

		v, err := item.Within(ctx, s)
		if err != nil {
			return Row{}, err
		}

		c.pos++

		return Row{v, runtime.Int(i)}, nil
	}), nil
}
