package lifetime

import "context"

func (s *Boundary) root() *Boundary {
	for s.up != nil {
		s = s.up
	}
	return s
}
func (s *Boundary) lock() *Boundary { r := s.root(); r.mu.Lock(); return r }
func (s *Boundary) unlock()         { s.root().mu.Unlock() }

// Admission is sealed across the ancestry before waiting. A returning
// producer or a live consumer holds one use. A mere saved context does not.
func (p *Boundary) child(ctx context.Context, build bool) (*Boundary, error) {
	cs := signals(ctx, p)
	p.lock()
	defer p.unlock()
	if err := p.check(cs); err != nil {
		return nil, err
	}
	s := &Boundary{Context: ctx, up: p, build: build, next: p.first}
	if s.next != nil {
		s.next.prev = s
	}
	p.first = s
	s.pending++
	return s, nil
}

func (s *Boundary) notify() {
	if s.wait != nil {
		close(s.wait)
		s.wait = nil
	}
}
func (s *Boundary) sleep() {
	if s.wait == nil {
		s.wait = make(chan struct{})
	}
	wait := s.wait
	s.unlock()
	<-wait
	s.lock()
}

func (s *Boundary) detach() {
	if s.prev != nil {
		s.prev.next = s.next
	} else {
		s.up.first = s.next
	}
	if s.next != nil {
		s.next.prev = s.prev
	}
	s.prev, s.next = nil, nil
}

// finish never invokes a release under the ledger lock. A parent which
// encounters an already draining child joins it before using its own tail.
func (s *Boundary) finish(handoff bool) (Policy, error) {
	root := s.lock()
	if s.closed {
		for !s.drained {
			s.sleep()
		}
		s.unlock()
		return Policy{}, nil
	}
	s.closed = true
	for s.pending != 0 {
		s.sleep()
	}
	s.offer = nil
	var err error
	for s.first != nil {
		child := s.first
		s.unlock()
		err = Join(err, child.End())
		s.lock()
	}
	var policy Policy
	if s.up != nil {
		for s.tail != nil {
			book := root.Policy.book
			release := s.tail.claim(book)
			book.busy++
			s.unlock()
			err = Join(err, invoke(release))
			s.lock()
			book.used--
			book.busy--
		}
		s.detach()
	} else {
		policy, s.Policy = s.Policy, Policy{}
		if !handoff {
			s.unlock()
			err = Join(err, policy.Close())
			s.lock()
		} else if err != nil {
			if policy.book == nil {
				policy.book = &account{}
			}
			policy.book.fault = Join(policy.book.fault, err)
		}
	}
	s.drained = true
	s.notify()
	s.unlock()
	return policy, err
}

func (s *Boundary) End() error      { _, err := s.finish(false); return err }
func (s *Boundary) Handoff() Policy { p, _ := s.finish(true); return p }
