package ownership

import "context"

// ConstructionScope is the admission side of a registered collection builder.
// Only the isolated request may reach a factory or a collection method.
type ConstructionScope interface {
	OwnershipPermit() Permit
	ConstructionRequest() context.Context
}

// ConstructionRequest also isolates implicit builds and argument inspection,
// which can invoke providers before a destination is declared.
func ConstructionRequest(scope context.Context) context.Context {
	switch build := scope.(type) {
	case standaloneBoundary:
		return scope
	case ConstructionScope:
		return build.ConstructionRequest()
	}

	request, _ := managedCursorRequest(scope)

	return request
}

// IsolateVisitor lets a builder keep a provider's per-item request without
// forwarding a host binding supplied by ForEach to the next callback.
func IsolateVisitor[V, K, B any](ctx context.Context, visit func(context.Context, V, K) (B, error)) func(context.Context, V, K) (B, error) {
	if _, direct := ctx.(standaloneBoundary); direct || ctx == nil {
		return visit
	}

	request, _ := ctx.Value(CursorIsolation).(IsolatedCursorRequest)
	if request.Isolate == nil {
		return visit
	}

	return func(c context.Context, value V, key K) (B, error) {
		return visit(request.Isolate(c), value, key)
	}
}
