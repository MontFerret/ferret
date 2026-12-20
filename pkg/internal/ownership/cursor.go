package ownership

import "context"

type (
	// CursorIsolator strips host authority from a derived I/O request.
	CursorIsolator func(context.Context) context.Context

	// IsolatedCursorRequest identifies a VM request that already has no
	// admission rights. Isolate strips a binding reintroduced by a visitor.
	IsolatedCursorRequest struct {
		Isolate CursorIsolator
	}

	// CursorIssuer projects an execution's existing permit for a cursor only.
	// The internal return type keeps this capability out of ordinary Go contexts.
	CursorIssuer interface {
		CursorScope(context.Context) CursorScope
	}

	// CursorScope separates admission from the request seen by the producer.
	CursorScope struct {
		context.Context
		Permit Permit
	}

	// CursorFailure identifies an assigned release fault for the VM's recovery
	// boundary. The caller still receives the work and cleanup in physical order.
	CursorFailure struct {
		Work    error
		Cleanup error
	}

	// CursorPanic carries a synchronous operation's release failure to the managed
	// panic boundary without assigning it to another run or callback.
	CursorPanic struct {
		Payload any
		Cleanup error
	}
)

// CursorRequest gives implicit traversal callbacks the execution's I/O
// request without the registered host's admission rights. Standalone and
// isolated calls continue to use their original context.
func CursorRequest(ctx context.Context) context.Context {
	switch ctx.(type) {
	case standaloneBoundary:
		return ctx
	}

	request, _ := managedCursorRequest(ctx)

	return request
}

// ManagedCursorRequest recognizes VM requests even through Go wrappers and
// isolated callbacks. The boolean selects managed borrowing rules. Only a
// concrete CursorIssuer can supply the separate permit for a fresh scan.
func ManagedCursorRequest(ctx context.Context) (context.Context, bool) {
	// The default VM passes a standalone boundary to every host call. Its Value
	// masks CursorIsolation, so answer without the lookup. The check stays
	// small enough to inline into every default-path caller.
	switch ctx.(type) {
	case standaloneBoundary:
		return ctx, false
	}

	return managedCursorRequest(ctx)
}

func managedCursorRequest(ctx context.Context) (context.Context, bool) {
	if issuer, ok := ctx.(CursorIssuer); ok {
		return issuer.CursorScope(ctx).Context, true
	}

	if ctx != nil {
		switch policy := ctx.Value(CursorIsolation).(type) {
		case CursorIsolator:
			return policy(ctx), true
		case IsolatedCursorRequest:
			return ctx, true
		}
	}

	return ctx, false
}

// OwnershipPermit is used by the existing private admission path only after
// the producer has declared a fresh cursor. Only Context reaches the producer.
func (s CursorScope) OwnershipPermit() Permit {
	return s.Permit
}

func (e *CursorFailure) Error() string {
	return Join(e.Work, e.Cleanup).Error()
}

func (e *CursorFailure) Unwrap() []error {
	if e.Work == nil {
		return []error{e.Cleanup}
	}

	return []error{e.Work, e.Cleanup}
}
