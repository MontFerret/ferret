package json

import (
	"bytes"
	"reflect"
	"slices"

	"github.com/MontFerret/ferret/v2/pkg/encoding/internal/codecutil"
)

type (
	// nesting tracks the containers open in one encoding operation. Keeping the
	// path, rather than a counter, lets a depth failure be identified as a cycle
	// without any lookup while values stay within the limit.
	nesting struct {
		open  []any
		limit int
		// keyStart is the position of the outermost map key being formatted, or
		// zero outside keys. A key always has its map open before it.
		keyStart int
	}

	// hostContainer identifies a Go container inside a boxed host value.
	hostContainer struct {
		pointer uintptr
		size    int
	}
)

// enter opens a container. Each successful call must be paired with leave.
func (n *nesting) enter(container any) error {
	// Key text is not part of the document's nesting, so the configured limit
	// does not stop a cyclic key. Look for the cycle at every step instead.
	if n.keyStart > 0 && n.identifiable(container) && slices.Contains(n.open[n.keyStart:], container) {
		return ErrCyclicValue
	}

	if depth, limit := n.usage(); depth >= limit {
		if n.repeats(container) {
			return ErrCyclicValue
		}

		return maxDepthError(limit)
	}

	n.open = append(n.open, container)

	return nil
}

func (n *nesting) leave() {
	n.truncate(len(n.open) - 1)
}

func (n *nesting) truncate(size int) {
	clear(n.open[size:])
	n.open = n.open[:size]
}

// beginKey separates the text of a map key from the document. The result must be
// passed to endKey. Keys inside a key's own values share its budget.
func (n *nesting) beginKey() int {
	previous := n.keyStart
	if previous == 0 {
		n.keyStart = len(n.open)
	}

	return previous
}

func (n *nesting) endKey(previous int) {
	n.keyStart = previous
}

// usage returns the current depth and the limit that applies to it.
func (n *nesting) usage() (depth, limit int) {
	if n.keyStart > 0 {
		return len(n.open) - n.keyStart, MaxDepthLimit
	}

	return len(n.open), n.limit
}

// checkOutput applies the limit to JSON produced outside the codec's traversal.
// It measures nesting only and does not validate the document. It calls check at
// bounded intervals in both passes.
func (n *nesting) checkOutput(data []byte, check func() error) error {
	depth, limit := n.usage()
	openers := 0

	for chunk := range slices.Chunk(data, codecutil.ChunkSize) {
		if err := check(); err != nil {
			return err
		}

		openers += bytes.Count(chunk, []byte{'['}) + bytes.Count(chunk, []byte{'{'})
	}

	if openers <= limit-depth {
		return nil
	}

	quoted := false
	checkpoint := 0

	for i := 0; i < len(data); i++ {
		if i >= checkpoint {
			if err := check(); err != nil {
				return err
			}

			checkpoint = i + codecutil.ChunkSize
		}

		switch char := data[i]; {
		case quoted && char == '\\':
			i++
		case char == '"':
			quoted = !quoted
		case quoted:
		case char == '[' || char == '{':
			depth++
			if depth > limit {
				return maxDepthError(limit)
			}
		case char == ']' || char == '}':
			depth--
		}
	}

	return nil
}

// repeats reports whether a container occurs twice on the open path. Siblings
// are never open together, so shared acyclic references do not count.
func (n *nesting) repeats(container any) bool {
	seen := make(map[any]struct{}, len(n.open)+1)

	for i := len(n.open); i >= 0; i-- {
		value := container
		if i < len(n.open) {
			value = n.open[i]
		}

		if !n.identifiable(value) {
			continue
		}

		if _, ok := seen[value]; ok {
			return true
		}

		seen[value] = struct{}{}
	}

	return false
}

// identifiable reports whether a container has an identity that is always safe
// to compare. Other dynamic types may not be comparable.
func (*nesting) identifiable(container any) bool {
	if host, ok := container.(hostContainer); ok {
		return host.pointer != 0
	}

	return reflect.TypeOf(container).Kind() == reflect.Pointer
}
