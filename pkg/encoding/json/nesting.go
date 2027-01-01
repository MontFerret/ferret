package json

import (
	"bytes"
	"reflect"
)

// nesting tracks the containers open in one encoding operation. Keeping the
// path, rather than a counter, lets a depth failure be identified as a cycle
// without any lookup while values stay within the limit.
type nesting struct {
	open  []any
	limit int
}

// enter opens a container. Each successful call must be paired with leave.
func (n *nesting) enter(container any) error {
	if len(n.open) >= n.limit {
		if n.repeats(container) {
			return ErrCyclicValue
		}

		return maxDepthError(n.limit)
	}

	n.open = append(n.open, container)

	return nil
}

func (n *nesting) leave() {
	last := len(n.open) - 1
	n.open[last] = nil
	n.open = n.open[:last]
}

// checkOutput applies the limit to JSON produced outside the codec's traversal.
// It measures nesting only and does not validate the document.
func (n *nesting) checkOutput(data []byte) error {
	depth := len(n.open)
	if bytes.Count(data, []byte{'['})+bytes.Count(data, []byte{'{'}) <= n.limit-depth {
		return nil
	}

	quoted := false

	for i := 0; i < len(data); i++ {
		switch char := data[i]; {
		case quoted && char == '\\':
			i++
		case char == '"':
			quoted = !quoted
		case quoted:
		case char == '[' || char == '{':
			depth++
			if depth > n.limit {
				return maxDepthError(n.limit)
			}
		case char == ']' || char == '}':
			depth--
		}
	}

	return nil
}

// repeats reports whether a container occurs twice on the open path. Siblings
// are never open together, so shared acyclic references do not count. Only
// pointers have an identity that is always safe to compare.
func (n *nesting) repeats(container any) bool {
	seen := make(map[any]struct{}, len(n.open)+1)

	for i := len(n.open); i >= 0; i-- {
		value := container
		if i < len(n.open) {
			value = n.open[i]
		}

		if reflect.TypeOf(value).Kind() != reflect.Pointer {
			continue
		}

		if _, ok := seen[value]; ok {
			return true
		}

		seen[value] = struct{}{}
	}

	return false
}
