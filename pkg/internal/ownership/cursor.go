package ownership

import "context"

type (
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
	if issuer, ok := ctx.(CursorIssuer); ok {
		return issuer.CursorScope(ctx).Context
	}

	return ctx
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
