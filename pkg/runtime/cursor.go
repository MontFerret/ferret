package runtime

import (
	"context"
	"errors"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	// CursorProvider is an Iterable that declares, before any resource opens,
	// whether a traversal borrows an existing iterator or must acquire a fresh
	// one. Ordinary in-memory iterables need not implement it: an undeclared
	// Iterate result is a loan. Consumers detect the declaration with
	// CursorProviderOf and prefer it, so a type that embeds a CursorProvider
	// and overrides Iterate must override CursorGrant as well.
	CursorProvider interface {
		Iterable
		// CursorGrant resolves the producer's declaration. It must not open a
		// physical resource; a fresh grant carries the factory that does.
		CursorGrant(ctx context.Context) (CursorGrant, error)
	}

	// CursorForwarder is a CursorProvider that wraps another Iterable and
	// forwards its declaration, such as sdk.IterableValue. ForwardsCursorGrant
	// reports whether the wrapped source declares a grant. When it does not,
	// consumers treat the wrapper as an undeclared Iterable and call Iterate,
	// never CursorGrant, so wrapping never changes how a traversal treats the
	// wrapped source.
	CursorForwarder interface {
		CursorProvider
		ForwardsCursorGrant() bool
	}

	// CursorFactory opens one fresh, exclusively held cursor. The traversal
	// takes the release obligation from the returned iterator: its canonical
	// acquisition when it is a ManagedResource, otherwise its Close method.
	// On error or panic the factory has already rolled back its partial work.
	CursorFactory func(ctx context.Context) (Iterator, error)

	// CursorGrant is a producer declaration: exactly one of a borrowed
	// iterator or a fresh-cursor factory. The zero grant is invalid.
	CursorGrant struct {
		borrowed Iterator
		open     CursorFactory
	}

	// Cursor is a traversal's handle on a granted iterator. Borrowed cursors
	// carry no obligation. A fresh cursor is privately owned by the traversal
	// until Close settles it or Publish transfers it. Cursor is not safe for
	// concurrent use.
	Cursor struct {
		iter    Iterator
		private *privateGrant
	}

	// privateGrant is one operation-owned acquisition shared by the cursor and
	// stream handles.
	privateGrant struct {
		owner       ownership.Owner
		acquisition Acquisition
		settled     bool
		published   bool
		standalone  bool
	}

	// permitHolder is implemented only by Ferret-issued call contexts.
	permitHolder interface {
		OwnershipPermit() ownership.Permit
	}

	// admission classifies the context a fresh operation takes authority from.
	admission uint8
)

const (
	// admissionStandalone is a Go call with no Ferret owner, including one
	// under a direct call context. The operation owns an account of one.
	admissionStandalone admission = iota
	// admissionIssued is a Ferret-issued call context. The operation shares
	// its invocation's account, revocation and cancellation.
	admissionIssued
	// admissionLost is a Go context derived from an issued one. It no longer
	// carries the capability, and falling back to a standalone account would
	// open a second budget beside the managed one, so the operation is refused.
	admissionLost
)

// BorrowedCursor declares that iter already exists and stays with its owner.
func BorrowedCursor(iter Iterator) CursorGrant {
	return CursorGrant{borrowed: iter}
}

// FreshCursor declares that the traversal must open an independent cursor.
func FreshCursor(open CursorFactory) CursorGrant {
	return CursorGrant{open: open}
}

// Borrowed returns the lent iterator of a borrowed grant.
func (g CursorGrant) Borrowed() (Iterator, bool) {
	return g.borrowed, g.borrowed != nil
}

// Fresh reports whether the grant declares a fresh cursor. A grant that is
// neither borrowed nor fresh is the invalid zero grant.
func (g CursorGrant) Fresh() bool {
	return g.open != nil
}

// CursorProviderOf returns source's cursor declaration. Consumers use it
// instead of a CursorProvider type assertion, so a CursorForwarder whose
// wrapped source declares nothing is undeclared.
func CursorProviderOf(source Iterable) (CursorProvider, bool) {
	provider, ok := source.(CursorProvider)
	if !ok {
		return nil, false
	}

	if forwarder, ok := provider.(CursorForwarder); ok && !forwarder.ForwardsCursorGrant() {
		return nil, false
	}

	return provider, true
}

// OpenCursor resolves the producer's grant and, for a fresh grant, acquires the
// cursor under ctx's authority. A managed VM callback grants admission only
// through an explicit OpenScopedCursor call. Implicit consumers such as
// ForEach do not inherit the callback's admission authority.
func OpenCursor(ctx context.Context, source Iterable) (Cursor, error) {
	cursor, _, err := openImplicitCursor(ctx, source)

	return cursor, err
}

// Keep the same isolated request for grant resolution, Iterate and Next.
// Passing the host context back to a borrowed iterator would let it open
// and publish a second cursor on the host's behalf.
func openImplicitCursor(ctx context.Context, source Iterable) (Cursor, context.Context, error) {
	request := ownership.CursorRequest(ctx)
	cursor, err := openCursor(ctx, request, source, nil)

	return cursor, request, err
}

// OpenScopedCursor resolves source's grant with ctx and takes admission
// authority from scope. A fresh grant under a Ferret-issued scope reserves one
// slot of the enclosing account before the factory runs and holds the cursor
// in a private scope. That scope stays bound to the issuing execution or isolated
// invocation. After revocation the cursor can only be closed. Close the cursor
// before the issuing call returns: a managed VM settles any cursor still open
// when its run ends, after which Close returns nil. A Close racing that
// settlement can instead return ErrOwnershipUnavailable; the cursor is still
// released exactly once. The issuer's
// cancellation rejects admission regardless of the request. A managed VM
// supplies the request without SDK authority to the grant and factory.
// Cancellation of that request can also prevent a fresh open.
//
// A scope with no Ferret owner makes the traversal its own operation: the
// cursor is still privately held and settled, but it cannot be published. A
// scope merely derived from an issued context has lost the capability and is
// refused with ErrOwnershipUnavailable before the factory runs; pass the
// original call context as scope and the derived context as ctx instead. A
// borrowed grant, or an Iterable without a declaration (see CursorProviderOf),
// yields a loan that Close leaves untouched under any scope.
func OpenScopedCursor(scope, ctx context.Context, source Iterable) (Cursor, error) {
	issuer, _ := scope.(ownership.CursorIssuer)
	if issuer == nil {
		// A derived scope cannot authorize a fresh cursor, but grant
		// resolution and loans still receive only the I/O request.
		ctx = ownership.CursorRequest(ctx)
	}

	return openCursor(scope, ctx, source, issuer)
}

func openCursor(scope, ctx context.Context, source Iterable, issuer ownership.CursorIssuer) (Cursor, error) {
	if source == nil {
		return Cursor{}, Error(ErrInvalidArgument, "iterable is nil")
	}

	var projected ownership.CursorScope
	if issuer != nil {
		projected = issuer.CursorScope(ctx)
		ctx = projected.Context
	}

	provider, ok := CursorProviderOf(source)
	if !ok {
		iter, err := source.Iterate(ctx)
		if err != nil {
			return Cursor{}, err
		}

		return Cursor{iter: iter}, nil
	}

	grant, err := provider.CursorGrant(ctx)
	if err != nil {
		return Cursor{}, err
	}

	if grant.borrowed != nil {
		return Cursor{iter: grant.borrowed}, nil
	}

	if grant.open == nil {
		return Cursor{}, ErrInvalidAcquisition
	}

	if issuer != nil {
		scope = projected
	}

	return openFreshCursor(scope, ctx, grant.open)
}

// Iterator returns the granted iterator.
func (c Cursor) Iterator() Iterator {
	return c.iter
}

// Close settles a privately held cursor with exactly one release attempt and
// returns that attempt's error. Borrowed, published and already settled
// cursors return nil.
func (c *Cursor) Close() error {
	return c.private.settle()
}

// Publish transfers a privately held cursor to the enclosing owner together
// with its existing charge, after which Close has nothing left to settle. A
// standalone traversal has no enclosing owner, and a returned invocation or a
// handed-off owner no longer accepts publication; both return
// ErrOwnershipUnavailable. A canceled invocation returns its cancellation.
// Either way the cursor stays private for Close. Publishing a borrowed cursor
// changes nothing.
func (c *Cursor) Publish() error {
	return c.private.publish()
}

func openFreshCursor(scope, ctx context.Context, open CursorFactory) (Cursor, error) {
	iter, grant, _, err := openPrivate(scope, ctx, true, open, releaseOf[Iterator])
	if err != nil {
		return Cursor{}, err
	}

	return Cursor{iter: iter, private: grant}, nil
}

func (p *privateGrant) settle() error {
	if p == nil || p.settled {
		return nil
	}

	p.settled = true

	var err error
	if !p.published {
		err = p.owner.Settle(&p.acquisition)
	}

	if drainErr := p.owner.Drain(); drainErr != nil {
		err = errors.Join(err, drainErr)
	}

	return err
}

func (p *privateGrant) publish() error {
	if p == nil || p.published {
		return nil
	}

	if p.settled {
		return ErrAcquisitionSettled
	}

	if p.standalone {
		return ErrOwnershipUnavailable
	}

	if err := p.owner.Publish(&p.acquisition); err != nil {
		return err
	}

	p.published = true
	// The private scope has nothing left to hold; sealing it now keeps the
	// enclosing owner's bookkeeping bounded.
	_ = p.owner.Drain()

	return nil
}

// openPrivate reserves, runs the factory and accepts its fresh output into the
// operation's private scope. On any failure the reservation is refunded and a
// still producer-owned output is released, while a foreign or settled handle is
// left to its owner. A failed factory keeps its partial output; its error is
// returned with ErrOwnershipUnavailable when the invocation was revoked. A
// handle output, such as a cursor, outlives the calling frame: if its holder
// never settles it, the issuing execution settles it at termination.
func openPrivate[T any](scope, ctx context.Context, handle bool, open func(context.Context) (T, error), acquisitionOf func(T) Acquisition) (_ T, _ *privateGrant, sourceFailed bool, err error) {
	var zero T
	arm, waiting := ownership.StreamAdmissionOf(scope)
	owner, standalone, err := privateScope(scope, handle)
	if err != nil {
		return zero, nil, false, arm.Rejected(err)
	}

	transferred := false
	defer func() {
		if !transferred {
			_ = owner.Drain()
		}
	}()

	var ticket ownership.Reservation
	permit := owner.PermitContext(ctx)
	if waiting {
		ticket, err = permit.ReserveAndStart()
	} else if ticket, err = permit.Reserve(); err == nil {
		err = ticket.Start()
	}

	if err != nil {
		return zero, nil, false, arm.Rejected(err)
	}

	var candidate Acquisition
	defer func() {
		if transferred {
			return
		}

		if _, ok := scope.(ownership.ConstructionScope); ok {
			err = ticket.AbortConstruction(candidate, err)
		} else {
			err = ticket.AbortFactory(candidate, err)
		}
	}()

	output, err := open(ctx)
	if err != nil {
		return zero, nil, true, err
	}

	candidate = acquisitionOf(output)
	if waiting {
		// Compiled waits keep rollback separate from the work failure.
		// A group also defers that rollback until all arms have joined.
		err = arm.CommitArm(ticket, candidate, owner)
		transferred = true
	} else {
		err = ticket.CommitAcquisition(candidate)
		transferred = err == nil
	}

	if err != nil {
		// The commit can reject a source's output or fail because the owner
		// revoked the operation. These are the commit's own errors, before
		// rollback can add another cause.
		sourceFailed := err != ErrOwnershipUnavailable && err != ErrAcquisitionLimit

		return zero, nil, sourceFailed, err
	}

	return output, &privateGrant{owner: owner, acquisition: candidate, standalone: standalone}, false, nil
}

// privateScope opens the operation's private scope. An issued scope publishes
// to its owner under its invocation's restrictions; a standalone operation
// owns an account of one.
func privateScope(scope context.Context, handle bool) (ownership.Owner, bool, error) {
	permit, kind := admissionOf(scope)
	switch kind {
	case admissionIssued:
		var (
			owner ownership.Owner
			err   error
		)

		if handle {
			owner, err = permit.PrivateHandle()
		} else {
			owner, err = permit.Private()
		}

		return owner, false, err
	case admissionLost:
		return ownership.Owner{}, false, ErrOwnershipUnavailable
	default:
		owner, err := ownership.NewExecution(1)

		return owner, true, err
	}
}

// admissionOf classifies scope. Only the concrete issued context yields a
// permit; the managed-origin marker a derived context still answers can refuse
// an operation but never authorize one.
func admissionOf(scope context.Context) (ownership.Permit, admission) {
	if holder, ok := scope.(permitHolder); ok {
		return holder.OwnershipPermit(), admissionIssued
	}

	if ownership.DerivesFromManaged(scope) {
		return ownership.Permit{}, admissionLost
	}

	return ownership.Permit{}, admissionStandalone
}

// releaseOf derives the release obligation of a fresh output. The factory
// contract establishes freshness; an output without any release action yields
// the invalid handle and is rejected at commit.
func releaseOf[T any](output T) Acquisition {
	if managed, ok := any(output).(ManagedResource); ok {
		return ownership.ResolveAcquisition(managed)
	}

	if closer, ok := any(output).(io.Closer); ok && !ownership.IsNil(closer) {
		return *NewAcquisition(closer.Close)
	}

	return Acquisition{}
}
