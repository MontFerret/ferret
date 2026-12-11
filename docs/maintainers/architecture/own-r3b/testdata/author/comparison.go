package author

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// BoundDB is a domain service bound to the execution at registration binding.
// Its transaction method owns private staging and the two acceptance points.
type BoundDB interface {
	OpenAndBegin(context.Context, Factory, func(runtime.Value) Factory) (runtime.Value, error)
}

// CommandPair is a witness-specific addition to R3a's one-factory request.
// The runtime must retain the first private grant while it constructs and
// executes the dependent command, then publish the pair in dependency order.
type CommandPair struct {
	First  Factory
	Second func(runtime.Value) Factory
}

func CommandTransaction(open Factory, begin func(runtime.Value) Factory) CommandPair {
	return CommandPair{First: open, Second: begin}
}

func ServiceTransaction(ctx context.Context, db BoundDB, open Factory, begin func(runtime.Value) Factory) (runtime.Value, error) {
	return db.OpenAndBegin(ctx, open, begin)
}
