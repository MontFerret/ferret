package ownership_test

import (
	"context"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// A permit opens private operation scopes against its owner's budget. The scope
// settles its own grants, publishes to the issuing owner and never touches the
// owner's other obligations.
func TestPermitPrivateScope(t *testing.T) {
	o := execution(t, 2)
	p := o.PermitContext(t.Context())
	var releases []string
	handle := func(label string) *runtime.Acquisition {
		return runtime.NewAcquisition(func() error { releases = append(releases, label); return nil })
	}
	kept := handle("kept")
	check(t, p.Adopt(kept), nil)

	child, err := p.Private()
	check(t, err, nil)
	cursor := handle("cursor")
	ticket := reserve(t, child.PermitContext(t.Context()))
	expectFull(t, p)
	check(t, ticket.Start(), nil)
	check(t, ticket.CommitAcquisition(ownership.ResolveAcquisition(cursor)), nil)
	check(t, o.Settle(cursor), ownership.ErrOwned)
	check(t, child.Settle(cursor), nil)
	check(t, child.Drain(), nil)
	if !slices.Equal(releases, []string{"cursor"}) {
		t.Fatalf("private settlement released %v", releases)
	}

	published := handle("published")
	work, err := p.Private()
	check(t, err, nil)
	check(t, work.Permit().Adopt(published), nil)
	check(t, work.Publish(published), nil)
	check(t, work.Settle(published), ownership.ErrOwned)
	check(t, work.Drain(), nil)
	expectFull(t, p)
	check(t, o.Drain(), nil)
	if !slices.Equal(releases, []string{"cursor", "published", "kept"}) {
		t.Fatalf("owner drain released %v", releases)
	}
}

func TestPermitPrivateRequiresAuthority(t *testing.T) {
	o := execution(t, 1)
	p := o.Permit()
	child, err := p.Private()
	check(t, err, nil)
	if _, err := child.Permit().Private(); err != ownership.ErrUnavailable {
		t.Fatalf("nested private scope = %v", err)
	}

	p.Revoke()
	if _, err := p.Private(); err != ownership.ErrUnavailable {
		t.Fatalf("revoked permit opened a scope: %v", err)
	}

	if _, err := (ownership.Permit{}).Private(); err != ownership.ErrUnavailable {
		t.Fatalf("zero permit opened a scope: %v", err)
	}

	result, err := o.Handoff()
	check(t, err, nil)
	if _, err := o.Permit().Private(); err != ownership.ErrUnavailable {
		t.Fatalf("handed-off execution opened a scope: %v", err)
	}

	work, err := result.PermitContext(context.Background()).Private()
	check(t, err, nil)
	attempts := 0
	h := runtime.NewAcquisition(func() error { attempts++; return nil })
	check(t, work.Permit().Adopt(h), nil)
	check(t, work.Publish(h), nil)
	check(t, child.Drain(), nil)
	check(t, work.Drain(), nil)
	check(t, result.Drain(), nil)
	if attempts != 1 {
		t.Fatalf("result released the published grant %d times", attempts)
	}
}
