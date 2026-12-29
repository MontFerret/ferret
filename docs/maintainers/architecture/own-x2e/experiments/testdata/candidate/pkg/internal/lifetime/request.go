package lifetime

import "context"

type (
	requestKey  struct{}
	readContext struct {
		context.Context
		private context.Context
	}
	signal struct {
		done    <-chan struct{}
		parent  context.Context
		request *Boundary
	}
)

// ReadContext uses the incoming Next request for I/O. Both managed chains
// constrain the same reservation, even under a later WithoutCancel.
func ReadContext(private, request context.Context) context.Context {
	return &readContext{request, private}
}
func (c *readContext) Value(k any) any {
	switch k.(type) {
	case key:
		return Lookup(c.private)
	case requestKey:
		return c
	}
	return c.Context.Value(k)
}

func listen(out []signal, c context.Context) []signal {
	if ch := c.Done(); ch != nil {
		out = append(out, signal{done: ch, parent: c})
	}
	return out
}

// Capture context methods before locking. The inherited Err call for a
// signaled custom context is still an explicit non-reentrancy limitation.
func signals(ctx context.Context, s *Boundary) []signal {
	var out []signal
	for a := s; a != nil; a = a.up {
		out = listen(out, a.Context)
	}
	out = listen(out, ctx)
	p, _ := ctx.Value(requestKey{}).(*readContext)
	if p == nil {
		return out
	}
	seen := map[*readContext]bool{}
	stack := []*readContext{p}
	for len(stack) > 0 {
		last := len(stack) - 1
		c := stack[last]
		stack = stack[:last]
		if seen[c] {
			continue
		}
		seen[c] = true
		for _, part := range []context.Context{c.private, c.Context} {
			out = listen(out, part)
			if inner, ok := part.Value(requestKey{}).(*readContext); ok {
				stack = append(stack, inner)
			}
		}
		if req := Lookup(c.Context); req != nil && req != s {
			out = append(out, signal{request: req})
			for a := req; a != nil; a = a.up {
				out = listen(out, a.Context)
			}
		}
	}
	return out
}

func (s *Boundary) expired() bool {
	for ; s != nil; s = s.up {
		if s.closed || s.stopped {
			return true
		}
	}
	return false
}
func (s *Boundary) check(cs []signal) error {
	if s.expired() {
		return ErrExpired
	}
	for _, c := range cs {
		if c.request != nil {
			if s.root() != c.request.root() {
				return ErrClaim
			}
			if c.request.expired() {
				return ErrExpired
			}
			continue
		}
		select {
		case <-c.done:
			return c.parent.Err()
		default:
		}
	}
	return nil
}

// An admitted read can also depend on a nested borrower's resources.
func requests(cs []signal, enter bool) {
	for _, c := range cs {
		if c.request != nil {
			if enter {
				c.request.pending++
			} else {
				c.request.leave()
			}
		}
	}
}
