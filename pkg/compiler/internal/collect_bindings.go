package internal

import (
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

// collectOutputBindings visits declarations in source order, excluding their input expressions.
func collectOutputBindings(ctx fql.ICollectClauseContext, visit func(fql.IBindingIdentifierContext)) {
	if grouping := ctx.CollectGrouping(); grouping != nil {
		for _, selector := range grouping.AllCollectSelector() {
			visit(selector.BindingIdentifier())
		}
	}
	if agg := ctx.CollectAggregator(); agg != nil {
		for _, selector := range agg.AllCollectAggregateSelector() {
			visit(selector.BindingIdentifier())
		}
	}
	if proj := ctx.CollectGroupProjection(); proj != nil {
		if selector := proj.CollectSelector(); selector != nil {
			visit(selector.BindingIdentifier())
		} else {
			visit(proj.BindingIdentifier())
		}
	}
	if counter := ctx.CollectCounter(); counter != nil {
		visit(counter.BindingIdentifier())
	}
}
