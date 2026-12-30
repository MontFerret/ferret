package optimization

import "github.com/MontFerret/ferret/v2/pkg/runtime"

// constState is the flat map constant propagation kept per block before
// constTable. The tests keep it as the model a table is checked against and as
// a reader for the folding helpers.
type constState map[int]runtime.Value

func (s constState) lookup(reg int) (runtime.Value, bool) {
	val, ok := s[reg]

	return val, ok
}
