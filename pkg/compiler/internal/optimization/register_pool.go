package optimization

import "container/heap"

type (
	// registerPool hands out the lowest register that is neither pinned nor in
	// use, without scanning up from the first register on every request.
	registerPool struct {
		pinned map[int]bool
		inUse  map[int]bool
		freed  intHeap
		next   int // every free register below next is in freed
	}

	intHeap []int
)

func newRegisterPool(pinned map[int]bool) *registerPool {
	return &registerPool{pinned: pinned, inUse: make(map[int]bool), next: 1}
}

// lowest returns the lowest free register without claiming it.
func (p *registerPool) lowest() int {
	for len(p.freed) > 0 {
		if reg := p.freed[0]; !p.pinned[reg] && !p.inUse[reg] {
			return reg
		}

		heap.Pop(&p.freed)
	}

	for p.pinned[p.next] || p.inUse[p.next] {
		p.next++
	}

	return p.next
}

func (p *registerPool) claim(reg int) {
	p.inUse[reg] = true
}

// release frees reg, whether or not lowest handed it out. Only a register
// below next goes into freed. The upward scan of lowest reaches the others,
// and an entry above next would be returned ahead of the free registers
// between next and it.
func (p *registerPool) release(reg int) {
	p.inUse[reg] = false

	if reg > 0 && reg < p.next {
		heap.Push(&p.freed, reg)
	}
}

func (h intHeap) Len() int           { return len(h) }
func (h intHeap) Less(i, j int) bool { return h[i] < h[j] }
func (h intHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *intHeap) Push(x any)        { *h = append(*h, x.(int)) }

func (h *intHeap) Pop() any {
	old := *h
	last := old[len(old)-1]
	*h = old[:len(old)-1]

	return last
}
