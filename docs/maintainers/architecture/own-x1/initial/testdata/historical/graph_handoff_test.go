package ownx1_test

type (
	graphProvider struct {
		issued, open, releases int
		retiring, stopped      bool
	}

	graphLease struct {
		provider *graphProvider
		payload  []byte
		id, refs int
		marked   bool
	}

	graphNode struct {
		view   *graphLease
		edges  []int
		opaque bool
	}

	graphResult struct {
		nodes  []graphNode
		held   []*graphLease
		visits int
	}
)

func (p *graphProvider) acquire(size int) *graphLease {
	p.issued++
	p.open++

	return &graphLease{provider: p, id: p.issued, refs: 1, payload: make([]byte, size)}
}

func (l *graphLease) use() int {
	if l.refs == 0 || l.provider.stopped {
		return -1
	}

	return l.id
}

func (l *graphLease) export() *graphLease {
	if l.refs == 0 {
		panic("export after release")
	}

	l.refs++

	return l
}

func (l *graphLease) drop() {
	l.refs--
	if l.refs < 0 {
		panic("duplicate release")
	}

	if l.refs == 0 {
		p := l.provider
		p.releases++
		p.open--
		p.stopped = p.retiring && p.open == 0
	}
}

// exports is the producer's exact list. Only P receives it.
func (p *graphProvider) handoff(mode string, batch []*graphLease, nodes []graphNode, exports ...*graphLease) graphResult {
	result := graphResult{nodes: nodes}

	switch mode {
	case "R":
		result.held = batch
	case "P":
		for _, lease := range exports {
			result.held = append(result.held, lease.export())
		}

		for _, lease := range batch {
			lease.drop()
		}
	case "G":
		if len(batch) != 0 {
			result.held = batch
			result.trace()
		}
	default:
		panic("unknown mode")
	}

	p.retiring = true
	p.stopped = p.open == 0

	return result
}

// Node IDs index a stable arena. An unknown edge cancels selection before
// any lease is released. Each lease belongs to exactly one batch.
func (r *graphResult) trace() {
	seen := make([]bool, len(r.nodes))
	stack := []int{0}

	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if seen[i] {
			continue
		}

		seen[i] = true
		r.visits++

		node := r.nodes[i]
		if node.opaque {
			return
		}

		if node.view != nil {
			node.view.marked = true
		}

		stack = append(stack, node.edges...)
	}

	kept := r.held[:0]

	for _, lease := range r.held {
		if lease.marked {
			kept = append(kept, lease)
		} else {
			lease.drop()
		}
	}

	// Remove discarded references beyond the shortened slice, too.
	clear(r.held[len(kept):])
	r.held = kept
}

func (r *graphResult) read() int {
	if len(r.nodes) == 0 {
		return -1
	}

	last := r.nodes[len(r.nodes)-1]
	if last.view == nil {
		return 0
	}

	return last.view.use()
}

func (r *graphResult) close() {
	for i := len(r.held) - 1; i >= 0; i-- {
		r.held[i].drop()
	}

	r.held = nil
	r.nodes = nil
}
