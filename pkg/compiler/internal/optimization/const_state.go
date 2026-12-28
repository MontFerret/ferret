package optimization

import "github.com/MontFerret/ferret/v2/pkg/runtime"

// The dataflow keeps one register-to-constant table per block edge. Most entries
// are the same from block to block, so copying a flat map at every block costs
// blocks times constants. constTable is a radix tree whose copies share their
// nodes: copying is constant time, a write copies one path, and merging or
// comparing two tables skips every subtree they share.

const (
	constBits  = 4
	constWidth = 1 << constBits
	constMask  = constWidth - 1
)

type (
	constReader interface {
		lookup(reg int) (runtime.Value, bool)
	}

	// constOwner marks the nodes a table may write in place. It must not be
	// zero-sized, so that separate allocations have separate addresses.
	constOwner struct{ _ byte }

	constNode struct {
		owner   *constOwner
		kids    []*constNode    // inner nodes
		values  []runtime.Value // leaves
		present uint16          // occupied slots of a leaf
		count   int             // entries below this node
		odd     int             // entries below it that do not equal themselves (NaN)
	}

	constTable struct {
		root  *constNode
		owner *constOwner
		shift int // bits of a register number below the root's digit
	}
)

func (s constState) lookup(reg int) (runtime.Value, bool) {
	val, ok := s[reg]

	return val, ok
}

// newConstTable returns an empty table for registers 0 through maxReg. The
// range is rounded up to a whole level of the tree. A register outside it is
// never known: lookup reports it absent, and set and remove leave the table as
// it is.
func newConstTable(maxReg int) constTable {
	shift := 0
	for maxReg>>shift >= constWidth {
		shift += constBits
	}

	return constTable{shift: shift}
}

// clone returns an independent copy. Neither table owns the shared nodes
// afterwards, so a write to either one copies them first.
func (t *constTable) clone() constTable {
	t.owner = nil

	return *t
}

// covers reports whether reg is within the table's range. The walk down the
// tree masks each digit of a register, so a register outside the range would
// land in the slot of one inside it.
func (t *constTable) covers(reg int) bool {
	return reg >= 0 && reg>>t.shift < constWidth
}

func (t *constTable) lookup(reg int) (runtime.Value, bool) {
	if !t.covers(reg) {
		return nil, false
	}

	n := t.root
	for shift := t.shift; n != nil; shift -= constBits {
		slot := (reg >> shift) & constMask
		if shift == 0 {
			if n.present&(1<<slot) == 0 {
				return nil, false
			}

			return n.values[slot], true
		}

		n = n.kids[slot]
	}

	return nil, false
}

func (t *constTable) set(reg int, val runtime.Value) {
	if !t.covers(reg) {
		return
	}

	old, had := t.lookup(reg)
	added, odd := 1, oddValue(val)

	if had {
		added = 0
		odd -= oddValue(old)
	}

	if t.owner == nil {
		t.owner = new(constOwner)
	}

	link := &t.root
	for shift := t.shift; ; shift -= constBits {
		n := t.writable(*link, shift == 0)
		*link = n
		n.count += added
		n.odd += odd
		slot := (reg >> shift) & constMask

		if shift == 0 {
			n.present |= 1 << slot
			n.values[slot] = val

			return
		}

		link = &n.kids[slot]
	}
}

func (t *constTable) remove(reg int) {
	old, had := t.lookup(reg)
	if !had {
		return
	}

	if t.owner == nil {
		t.owner = new(constOwner)
	}

	link := &t.root
	for shift := t.shift; ; shift -= constBits {
		if (*link).count == 1 {
			*link = nil

			return
		}

		n := t.writable(*link, shift == 0)
		*link = n
		n.count--
		n.odd -= oddValue(old)
		slot := (reg >> shift) & constMask

		if shift == 0 {
			n.present &^= 1 << slot
			n.values[slot] = nil

			return
		}

		link = &n.kids[slot]
	}
}

func (t *constTable) writable(n *constNode, leaf bool) *constNode {
	if n != nil && n.owner == t.owner {
		return n
	}

	out := &constNode{owner: t.owner}
	if leaf {
		out.values = make([]runtime.Value, constWidth)
	} else {
		out.kids = make([]*constNode, constWidth)
	}

	if n != nil {
		copy(out.values, n.values)
		copy(out.kids, n.kids)
		out.present, out.count, out.odd = n.present, n.count, n.odd
	}

	return out
}

func oddValue(val runtime.Value) int {
	if constEqual(val, val) {
		return 0
	}

	return 1
}

// equalConstTables reports whether both tables hold the same registers with
// constEqual values.
func equalConstTables(a, b constTable) bool {
	return equalConstNodes(a.root, b.root)
}

func equalConstNodes(a, b *constNode) bool {
	if a == nil || b == nil {
		return a == b
	}

	if a == b && a.odd == 0 {
		return true
	}

	if a.count != b.count || a.present != b.present {
		return false
	}

	for i, val := range a.values {
		if a.present&(1<<i) != 0 && !constEqual(val, b.values[i]) {
			return false
		}
	}

	for i, kid := range a.kids {
		if !equalConstNodes(kid, b.kids[i]) {
			return false
		}
	}

	return true
}

// meetConstTables returns the entries on which both tables agree. The result
// shares nodes with them, so neither may write those nodes in place afterwards.
func meetConstTables(a, b *constTable) constTable {
	a.owner, b.owner = nil, nil

	return constTable{root: meetConstNodes(a.root, b.root), shift: a.shift}
}

// meetConstNodes keeps the entries of a that b holds with a constEqual value,
// returning a itself when that is all of them.
func meetConstNodes(a, b *constNode) *constNode {
	if a == nil || b == nil {
		return nil
	}

	if a == b && a.odd == 0 {
		return a
	}

	if a.values != nil {
		keep := a.present & b.present
		for i := range constWidth {
			if keep&(1<<i) != 0 && !constEqual(a.values[i], b.values[i]) {
				keep &^= 1 << i
			}
		}

		if keep == a.present {
			return a
		}

		if keep == 0 {
			return nil
		}

		// Only values equal to themselves are kept, so odd stays zero.
		out := &constNode{values: make([]runtime.Value, constWidth), present: keep}
		for i := range constWidth {
			if keep&(1<<i) != 0 {
				out.values[i] = a.values[i]
				out.count++
			}
		}

		return out
	}

	var kids [constWidth]*constNode

	same, count := true, 0
	for i := range constWidth {
		kid := meetConstNodes(a.kids[i], b.kids[i])
		kids[i] = kid
		same = same && kid == a.kids[i]

		if kid != nil {
			count += kid.count
		}
	}

	if same {
		return a
	}

	if count == 0 {
		return nil
	}

	return &constNode{kids: append([]*constNode(nil), kids[:]...), count: count}
}
