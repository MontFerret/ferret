package ownership

import (
	"runtime"
	"testing"
	"weak"
)

func TestCollidingDiagnosticIDsKeepBothGrants(t *testing.T) {
	attempts := [2]int{}
	first := NewAcquisition(func() error { attempts[0]++; return nil })
	second := NewAcquisition(func() error { attempts[1]++; return nil })
	// Arrange a collision before publishing either immutable identity.
	second.state.id = first.ResourceID()
	firstKey, firstOK := IdentityOf(first)
	secondKey, secondOK := IdentityOf(second)
	if !firstOK || !secondOK || firstKey == secondKey {
		t.Fatal("independent grants with the same diagnostic ID must have distinct tracking identities")
	}

	o, err := NewExecution(2)
	if err != nil {
		t.Fatal(err)
	}

	p := o.Permit()
	for _, handle := range []*Acquisition{first, second} {
		if err := p.Adopt(handle); err != nil {
			t.Fatal(err)
		}
	}

	if err := o.Settle(first); err != nil || attempts != [2]int{1, 0} {
		t.Fatalf("first settlement = %v, physical attempts = %v", err, attempts)
	}

	if err := o.Drain(); err != nil || attempts != [2]int{1, 1} {
		t.Fatalf("drain = %v, physical attempts = %v", err, attempts)
	}
}

func TestStorageAtFixedPeak(t *testing.T) {
	const peak = 8
	o, err := NewExecution(peak)
	if err != nil {
		t.Fatal(err)
	}
	p := o.Permit()
	a := o.scope.account
	var stale [peak]*Acquisition
	var attempts, accepted int

	for _, total := range []int{80, 8000, 80000} {
		for accepted < total {
			var tickets [peak]Reservation
			for i := range tickets {
				ticket, err := p.Reserve()
				if err != nil {
					t.Fatal(err)
				}
				tickets[i] = ticket
			}
			if o.scope.pending.Len() != peak {
				t.Fatalf("pending storage = %d", o.scope.pending.Len())
			}
			for i, ticket := range tickets {
				h := NewAcquisition(func() error { attempts++; return nil })
				if err := ticket.Start(); err != nil {
					t.Fatal(err)
				}
				if err := ticket.Commit(h); err != nil {
					t.Fatal(err)
				}
				if ticket.ticket.entry != nil || ticket.ticket.grant != nil || ticket.ticket.pending != nil {
					t.Fatal("converted reservation retained its node or permit")
				}
				stale[i] = h
			}
			if o.scope.ledger.order.Len() != peak || o.scope.pending.Front() != nil {
				t.Fatal("live order or pending storage differs from physical grants")
			}
			for _, h := range stale {
				if err := o.Settle(h); err != nil {
					t.Fatal(err)
				}
				if s := h.state; s.owner != nil || s.entry != nil || s.release != nil {
					t.Fatal("stale handle retained its owner, order node or release action")
				}
			}
			accepted += peak
		}
		if attempts != accepted || a.charged != 0 || o.scope.ledger.order.Front() != nil || o.scope.pending.Back() != nil {
			t.Fatalf("after %d accepts, releases=%d charged=%d", accepted, attempts, a.charged)
		}
		runtime.GC()
		var sample runtime.MemStats
		runtime.ReadMemStats(&sample)
		t.Logf("total=%d peak=%d outstanding=0 order=0 pending=0 post-GC HeapAlloc=%d B", total, peak, sample.HeapAlloc)
	}
	if err := o.Drain(); err != nil || o.scope.ledger != nil || o.scope.pending != nil {
		t.Fatalf("ledger retained at disposal: %v", err)
	}

	runtime.KeepAlive(stale)
}

func TestStaleHandleDetachesFormerLedger(t *testing.T) {
	stale, former, released := func() (*Acquisition, weak.Pointer[ledger], weak.Pointer[[4096]byte]) {
		o, err := NewExecution(1)
		if err != nil {
			t.Fatal(err)
		}
		token := new([4096]byte)
		h := NewAcquisition(func() error { token[0]++; return nil })
		if err := o.Permit().Adopt(h); err != nil {
			t.Fatal(err)
		}
		l := weak.Make(o.scope.ledger)
		if err := o.Drain(); err != nil {
			t.Fatal(err)
		}

		return h, l, weak.Make(token)
	}()
	if s := stale.state; s.release != nil || s.owner != nil || s.entry != nil {
		t.Fatal("stale alias has an outgoing ownership link")
	}
	runtime.GC()
	t.Logf("post-GC former ledger reachable=%t, captured buffer reachable=%t", former.Value() != nil, released.Value() != nil)
	runtime.KeepAlive(stale)
}

// A settled private scope keeps only its account: not the permit that opened
// it, the enclosing owner or a ledger. A retained stale cursor therefore pins
// neither the invocation's context nor the execution. Revoking the permit drops
// its owner link as well, so a stale call context pins no execution either.
func TestSettledPrivateScopeDropsItsOrigin(t *testing.T) {
	o, err := NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	p := o.PermitContext(t.Context())
	work, err := p.Private()
	if err != nil {
		t.Fatal(err)
	}
	if work.scope.origin != p.grant || work.scope.parent != o.scope {
		t.Fatal("private scope is not bound to its permit and owner")
	}

	attempts := 0
	h := NewAcquisition(func() error { attempts++; return nil })
	ticket, err := work.Permit().Reserve()
	if err != nil {
		t.Fatal(err)
	}
	if err := ticket.Start(); err != nil {
		t.Fatal(err)
	}
	if err := ticket.CommitAcquisition(ResolveAcquisition(h)); err != nil {
		t.Fatal(err)
	}
	if ticket.ticket.grant != nil || ticket.ticket.pending != nil || ticket.ticket.entry != nil {
		t.Fatal("completed reservation kept its grant or pending link")
	}

	if err := work.Settle(h); err != nil || attempts != 1 {
		t.Fatalf("settle = %v, attempts = %d", err, attempts)
	}
	if err := work.Drain(); err != nil {
		t.Fatal(err)
	}
	if s := work.scope; s.origin != nil || s.parent != nil || s.ledger != nil || s.pending != nil {
		t.Fatal("settled private scope kept a link to its permit, owner or ledger")
	}

	p.Revoke()
	if p.grant.owner != nil {
		t.Fatal("revoked permit kept its owner")
	}
	if o.scope.account.charged != 0 || o.scope.pending.Len() != 0 {
		t.Fatalf("charged = %d, pending = %d", o.scope.account.charged, o.scope.pending.Len())
	}
	if err := o.Drain(); err != nil || attempts != 1 {
		t.Fatalf("drain = %v, attempts = %d", err, attempts)
	}
}

// Repeated private operations leave no ledger, pending or scope storage behind.
func TestPrivateScopeCyclesPlateau(t *testing.T) {
	o, err := NewExecution(2)
	if err != nil {
		t.Fatal(err)
	}
	p := o.Permit()
	a := o.scope.account
	attempts := 0
	for cycle := 0; cycle < 20000; cycle++ {
		child, err := p.Private()
		if err != nil {
			t.Fatal(err)
		}
		ticket, err := child.Permit().Reserve()
		if err != nil {
			t.Fatal(err)
		}
		if o.scope.pending.Len() != 1 || a.charged != 1 {
			t.Fatalf("cycle %d: pending=%d charged=%d", cycle, o.scope.pending.Len(), a.charged)
		}
		h := NewAcquisition(func() error { attempts++; return nil })
		if err := ticket.Start(); err != nil {
			t.Fatal(err)
		}
		if err := ticket.CommitAcquisition(ResolveAcquisition(h)); err != nil {
			t.Fatal(err)
		}
		if o.scope.pending.Len() != 0 || child.scope.ledger.order.Len() != 1 || o.scope.ledger != nil {
			t.Fatalf("cycle %d: private grant leaked into the parent", cycle)
		}
		if err := child.Settle(h); err != nil {
			t.Fatal(err)
		}
		if err := child.Drain(); err != nil {
			t.Fatal(err)
		}
		if a.charged != 0 || child.scope.ledger != nil || o.scope.pending.Len() != 0 {
			t.Fatalf("cycle %d: charged=%d", cycle, a.charged)
		}
	}
	if attempts != 20000 || o.scope.ledger != nil {
		t.Fatalf("attempts=%d", attempts)
	}
	if err := o.Drain(); err != nil {
		t.Fatal(err)
	}
}

func TestHandoffPreservesCollidingDuties(t *testing.T) {
	for _, first := range []int{0, 1} {
		o, err := NewExecution(2)
		if err != nil {
			t.Fatal(err)
		}
		p := o.Permit()
		var trace []int
		var handles [2]*Acquisition
		for i := range handles {
			handles[i] = NewAcquisition(func() error {
				trace = append(trace, i)

				return nil
			})
		}

		handles[1].state.id = handles[0].ResourceID()
		for _, i := range []int{first, 1 - first} {
			if err := p.Adopt(handles[i]); err != nil {
				t.Fatal(err)
			}
		}
		p.Seal()
		result, err := o.Handoff()
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range handles {
			copyOfHandle := *h
			if err := result.Permit().Adopt(&copyOfHandle); err != nil {
				t.Fatal(err)
			}
		}
		if err := result.Drain(); err != nil || len(trace) != 2 || trace[0] != 1-first || trace[1] != first {
			t.Fatalf("first=%d trace=%v err=%v", first, trace, err)
		}
	}
}
