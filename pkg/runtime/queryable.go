package runtime

import (
	"context"
)

type (
	// Query describes a query operation passed to a Queryable value.
	// Kind contains the explicit dialect supplied by USING. EmptyString means
	// the caller did not provide a dialect and the queryable should use its
	// default query behavior or return a user-facing error if it has none.
	// Params contains query input supplied by WITH, while Options contains
	// execution policy supplied by OPTIONS.
	Query struct {
		Options    Value  `json:"options"`
		Params     Value  `json:"params"`
		Kind       String `json:"kind"`
		Expression String `json:"expression"`
	}

	// QueryFunc is the list-returning query implementation used by default modifier helpers.
	QueryFunc func(context.Context, Query) (List, error)

	// ManagedQueryFunc is the list-returning query implementation used by the
	// managed default modifiers. A producer that acquires a resource for its
	// result publishes it through ctx.Adopt before returning; borrowed data is
	// returned as is. The default modifiers never settle a returned list, so a
	// child selected from it keeps its backing.
	ManagedQueryFunc func(CallContext, Query) (List, error)

	// ManagedQueryable is the query capability for producers that may acquire
	// resources. It replaces Queryable for those producers at the ownership
	// activation (Task 2.7e); until then the VM dispatches Queryable only.
	ManagedQueryable interface {
		// Query returns every matching value.
		Query(ctx CallContext, q Query) (List, error)
		// QueryOne returns the first matching value or None when there is no match.
		QueryOne(ctx CallContext, q Query) (Value, error)
		// QueryCount returns the number of matching values.
		QueryCount(ctx CallContext, q Query) (Int, error)
		// QueryExists reports whether at least one value matches.
		QueryExists(ctx CallContext, q Query) (Boolean, error)
	}

	// Queryable allows values to handle operator index queries and query modifiers.
	// Implementations must observe ctx while remote or blocking work is in progress.
	Queryable interface {
		// Query returns every matching value.
		Query(ctx context.Context, q Query) (List, error)
		// QueryOne returns the first matching value or None when there is no match.
		QueryOne(ctx context.Context, q Query) (Value, error)
		// QueryCount returns the number of matching values.
		QueryCount(ctx context.Context, q Query) (Int, error)
		// QueryExists reports whether at least one value matches.
		QueryExists(ctx context.Context, q Query) (Boolean, error)
	}
)

// DefaultQueryOne implements QUERY ONE by materializing the list-returning query result.
func DefaultQueryOne(ctx context.Context, q Query, query QueryFunc) (Value, error) {
	return queryOne(ctx, func() (List, error) { return query(ctx, q) })
}

// DefaultQueryCount implements QUERY COUNT by materializing the list-returning query result.
func DefaultQueryCount(ctx context.Context, q Query, query QueryFunc) (Int, error) {
	return queryCount(ctx, func() (List, error) { return query(ctx, q) })
}

// DefaultQueryExists implements QUERY EXISTS by materializing the list-returning query result.
func DefaultQueryExists(ctx context.Context, q Query, query QueryFunc) (Boolean, error) {
	length, err := DefaultQueryCount(ctx, q, query)
	if err != nil {
		return False, err
	}

	return NewBoolean(length != 0), nil
}

// DefaultQueryOneWith implements QUERY ONE for a managed producer. The selected
// child is borrowed from the returned list, whose owner keeps it alive.
func DefaultQueryOneWith(ctx CallContext, q Query, query ManagedQueryFunc) (Value, error) {
	return queryOne(ctx, func() (List, error) { return query(ctx, q) })
}

// DefaultQueryCountWith implements QUERY COUNT for a managed producer. The
// returned list is measured and left to its owner.
func DefaultQueryCountWith(ctx CallContext, q Query, query ManagedQueryFunc) (Int, error) {
	return queryCount(ctx, func() (List, error) { return query(ctx, q) })
}

// DefaultQueryExistsWith implements QUERY EXISTS for a managed producer.
func DefaultQueryExistsWith(ctx CallContext, q Query, query ManagedQueryFunc) (Boolean, error) {
	length, err := DefaultQueryCountWith(ctx, q, query)
	if err != nil {
		return False, err
	}

	return NewBoolean(length != 0), nil
}

func queryOne(ctx context.Context, query func() (List, error)) (Value, error) {
	out, err := query()
	if err != nil {
		return None, err
	}

	length, err := queryResultLength(ctx, out)
	if err != nil {
		return None, err
	}

	if length == 0 {
		return None, nil
	}

	return out.At(ctx, ZeroInt)
}

func queryCount(ctx context.Context, query func() (List, error)) (Int, error) {
	out, err := query()
	if err != nil {
		return ZeroInt, err
	}

	return queryResultLength(ctx, out)
}

func queryResultLength(ctx context.Context, out List) (Int, error) {
	if out == nil {
		return ZeroInt, nil
	}

	return out.Length(ctx)
}
