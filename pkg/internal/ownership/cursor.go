package ownership

import "context"

type (
	// CursorIsolator strips host authority from a derived I/O request.
	CursorIsolator func(context.Context) context.Context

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

	// CursorPanic carries a synchronous scan's release failure to the managed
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
	request, _ := ManagedCursorRequest(ctx)

	return request
}

// ManagedCursorRequest recognizes VM host requests even through Go wrappers.
// The boolean selects managed borrowing rules. Only a concrete CursorIssuer
// can supply the separate permit for an explicit fresh open.
func ManagedCursorRequest(ctx context.Context) (context.Context, bool) {
	if issuer, ok := ctx.(CursorIssuer); ok {
		return issuer.CursorScope(ctx).Context, true
	}

	if ctx != nil {
		if isolate, ok := ctx.Value(CursorIsolation).(CursorIsolator); ok {
			return isolate(ctx), true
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
