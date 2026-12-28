package optimization

import (
	"math"
	"math/rand"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// constState is the flat map constant propagation kept per block before
// constTable. The tests keep it as the model a table is checked against and as
// a reader for the folding helpers.
type constState map[int]runtime.Value

func (s constState) lookup(reg int) (runtime.Value, bool) {
	val, ok := s[reg]

	return val, ok
}

// TestConstTableAgainstMapModel drives constTable and a plain map through the
// same random writes, copies, merges and comparisons.
func TestConstTableAgainstMapModel(t *testing.T) {
	equal := func(a, b constState) bool {
		if len(a) != len(b) {
			return false
		}

		for reg, val := range a {
			if other, ok := b[reg]; !ok || !constEqual(val, other) {
				return false
			}
		}

		return true
	}

	// NaN does not equal itself, which the shared-subtree shortcuts must respect.
	values := []runtime.Value{
		runtime.Int(1), runtime.Int(2), runtime.Float(1), runtime.Float(math.NaN()),
		runtime.NewString("a"), runtime.True, runtime.None,
	}

	for seed := range 500 {
		r := rand.New(rand.NewSource(int64(seed)))
		limit := []int{3, 15, 16, 17, 255, 256, 5000}[r.Intn(7)]
		pool := values

		if seed%2 == 0 {
			pool = values[:2]
		}

		start := newConstTable(limit)
		tables := []*constTable{&start}
		models := []constState{{}}

		for range 150 {
			i, j := r.Intn(len(tables)), r.Intn(len(tables))
			reg := r.Intn(limit + 1)

			if r.Intn(2) == 0 {
				reg = r.Intn(min(limit, 6) + 1)
			}

			switch r.Intn(9) {
			case 0, 1, 2, 3:
				val := pool[r.Intn(len(pool))]
				tables[i].set(reg, val)
				models[i][reg] = val
			case 4:
				tables[i].remove(reg)
				delete(models[i], reg)
			case 5:
				copied, model := tables[i].clone(), constState{}
				for k, v := range models[i] {
					model[k] = v
				}

				tables, models = append(tables, &copied), append(models, model)
			case 6:
				met, model := tables[i].meet(tables[j]), constState{}
				for k, v := range models[i] {
					if other, ok := models[j][k]; ok && constEqual(v, other) {
						model[k] = v
					}
				}

				tables, models = append(tables, &met), append(models, model)
			default:
				if got, want := tables[i].equal(tables[j]), equal(models[i], models[j]); got != want {
					t.Fatalf("seed %d: equal = %v, want %v for %v and %v", seed, got, want, models[i], models[j])
				}
			}
		}

		// Every table is checked, so that a write reaching a copy shows up.
		for i, table := range tables {
			size := 0
			if table.root != nil {
				size = table.root.count
			}

			if size != len(models[i]) {
				t.Fatalf("seed %d: size %d, want %d", seed, size, len(models[i]))
			}

			for reg := range limit + 2 {
				got, ok := table.lookup(reg)
				want, wantOK := models[i][reg]

				if ok != wantOK || (ok && constEqual(want, want) && got != want) {
					t.Fatalf("seed %d: lookup(%d) = %v, %v; want %v, %v", seed, reg, got, ok, want, wantOK)
				}
			}
		}
	}
}

// TestConstTableIgnoresWritesOutsideItsRange writes registers a table was not
// made for. The walk down the tree masks each digit of a register, so without
// the range check in set such a write lands on a register inside the range and
// replaces its constant.
func TestConstTableIgnoresWritesOutsideItsRange(t *testing.T) {
	kept, stray := runtime.NewInt(1), runtime.NewInt(2)

	for _, tc := range []struct {
		name    string
		maxReg  int
		held    int
		outside int
	}{
		{name: "first register above one leaf", maxReg: 15, held: 0, outside: 16},
		{name: "a leaf above, another slot", maxReg: 15, held: 7, outside: 16 + 7},
		{name: "first register above two levels", maxReg: 255, held: 0, outside: 256},
		{name: "two levels above, another leaf", maxReg: 255, held: 200, outside: 256 + 200},
		{name: "above a range rounded up", maxReg: 16, held: 3, outside: 256 + 3},
		{name: "negative register", maxReg: 15, held: 15, outside: -1},
		{name: "negative register below two levels", maxReg: 255, held: 255, outside: -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := newConstTable(tc.maxReg)
			table.set(tc.held, kept)
			table.set(tc.outside, stray)

			if got, ok := table.lookup(tc.held); !ok || got != kept {
				t.Fatalf("lookup(%d) = %v, %t after a write to %d; want %v, true", tc.held, got, ok, tc.outside, kept)
			}

			if got, ok := table.lookup(tc.outside); ok {
				t.Fatalf("lookup(%d) = %v, true; want it unknown", tc.outside, got)
			}

			if table.root.count != 1 {
				t.Fatalf("table holds %d entries, want 1", table.root.count)
			}
		})
	}
}
