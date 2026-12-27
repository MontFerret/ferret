package core

type (
	Label struct {
		name string
		id   labelID
		addr int
	}

	// Anchor names an instruction boundary recorded while lowering. The
	// emitter keeps it current when instructions are inserted ahead of it,
	// so metadata built from anchors resolves only when the program is built.
	// The zero Anchor names no boundary.
	Anchor struct {
		id anchorID
	}

	labelID int

	anchorID int

	labelRef struct {
		pos   int
		field int
	}
)

func (l Label) String() string {
	return l.name
}

// Valid reports whether the anchor was created by an emitter.
func (a Anchor) Valid() bool {
	return a.id > 0
}
