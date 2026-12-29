package main

// Retain the checked acquisition and canonical record implementation. A tree
// tracks children independently of their reservation order. One root lock
// protects links, local counts and the existing shared account.
func ledger() {
	n := "pkg/internal/lifetime/boundary.go"
	s := replace(from("B1s", n),
		"\"log\"", "",
		"up      *Boundary", "up,first,next,prev *Boundary\n offer *ticket\n drained bool",
		"tail             *record", "fault error\n tail *record",
		"local      *Boundary", "local, issuer *Boundary",
		"close(s.wait)", "close(s.wait);s.wait=nil",
		"b := p.book\n\tif b != nil {", "b := p.book\n if b!=nil{err=b.fault;b.fault=nil",
		"s.mu.Lock(); s.stopped = true; s.mu.Unlock()", "s.lock(); s.stopped = true; s.unlock()")
	s = span(s, "// Open returns", "func (s *Boundary) leave()", "")
	s = span(s, "// All multi-boundary", "func (s *Boundary) charge()", "")
	s = span(s, "func (s *Boundary) seal()", "// Close operates", "")
	save(n, s)
	n = "pkg/internal/lifetime/acquire.go"
	s = replace(from("B1s", n),
		"s.pending++\n\tb.busy++", "s.pending++; requests(cs,true); b.busy++", "b.busy--\n\t\ts.leave()", "b.busy--; requests(cs,false);s.leave()",
		"d.owner.Store(spent)", "d.issuer=nil;d.owner.Store(spent)",
		"g.d.link(&b.tail)", "g.d.issuer=root;g.d.link(&b.tail)",
		"d.owner.Store(b)", "d.issuer=root;d.owner.Store(b)",
		"d.unlink(b)\n\td.link(&b.tail)", "d.unlink(b);d.issuer=nil;d.link(&b.tail)",
		"d.owner.Load() != b || d.local != nil && d.local != s", "d.owner.Load()!=b || d.issuer!=root || d.local!=nil && d.local!=s",
		"d.local != nil && s.pending != 0 || d.local == nil && root.pending != 0", "d.local!=nil && (s.pending!=0 || s.first!=nil || s.offer!=nil) || d.local==nil && (root.pending!=0 || root.first!=nil)")
	save(n, s)
}
