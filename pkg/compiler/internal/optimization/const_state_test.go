package optimization

import (
	"fmt"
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

				if ok != wantOK || (ok && !sameStoredConst(got, want)) {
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
	kept, stray := runtime.NewInt(7), runtime.NewInt(42)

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

func TestConstTableRadixBoundaries(t *testing.T) {
	for _, boundary := range []int{16, 256, 4096, 65536} {
		t.Run(fmt.Sprint(boundary), func(t *testing.T) {
			small := newConstTable(boundary - 1)
			large := newConstTable(boundary)

			for _, reg := range []int{0, 7, boundary - 1} {
				small.set(reg, runtime.Int(7))
				large.set(reg, runtime.Int(7))
			}

			before := small.clone()
			for _, reg := range []int{boundary, boundary + 7, -1, math.MinInt} {
				small.set(reg, runtime.Int(42))
				small.remove(reg)
				checkConstFact(t, &small, reg, nil)
			}

			for _, reg := range []int{0, 7, boundary - 1} {
				checkConstFact(t, &small, reg, runtime.Int(7))
			}

			if small.root != before.root || small.owner != nil {
				t.Fatal("out-of-range edit changed the table")
			}

			// A single extra digit covers the whole next level.
			for _, reg := range []int{boundary, boundary + 7, boundary*16 - 1} {
				large.set(reg, runtime.Int(42))
			}

			for _, reg := range []int{0, 7, boundary - 1} {
				checkConstFact(t, &large, reg, runtime.Int(7))
			}

			for _, reg := range []int{boundary, boundary + 7, boundary*16 - 1} {
				checkConstFact(t, &large, reg, runtime.Int(42))
			}
		})
	}

	sparse := newConstTable(math.MaxInt)
	sparse.set(0, runtime.None)
	sparse.set(math.MaxInt, runtime.True)
	sparse.set(-1, runtime.False)
	sparse.remove(-1)
	checkConstFact(t, &sparse, -1, nil)
	checkConstFact(t, &sparse, 0, runtime.None)
	checkConstFact(t, &sparse, math.MaxInt, runtime.True)
}

func TestConstTableCloneIsolation(t *testing.T) {
	a := newConstTable(255)
	a.set(1, runtime.NewString("old"))
	a.set(2, runtime.None)
	a.set(17, runtime.Int(3))
	b := a.clone()
	if a.root != b.root {
		t.Fatal("clone did not share the root")
	}

	a.remove(1)
	checkConstFact(t, &b, 1, runtime.NewString("old"))

	if a.root.kids[0] == b.root.kids[0] || a.root.kids[1] != b.root.kids[1] {
		t.Fatal("editing a clone must copy just the changed path")
	}

	if a.root.kids[0].values[1] != nil {
		t.Fatal("removed value still held in leaf")
	}

	b.set(2, runtime.False)
	b.remove(17)
	checkConstFact(t, &a, 2, runtime.None)
	checkConstFact(t, &a, 17, runtime.Int(3))
	checkConstFact(t, &b, 17, nil)
	a.remove(2)
	a.remove(17)

	empty := newConstTable(255)
	if a.root != nil || !a.equal(&empty) {
		t.Fatal("deleting the last entry must empty the tree")
	}
}

func TestConstTableMeetIsolation(t *testing.T) {
	a, b := newConstTable(255), newConstTable(255)
	for _, table := range []*constTable{&a, &b} {
		table.set(1, runtime.Int(7))
		table.set(17, runtime.None)
	}

	joined := a.meet(&b)
	if joined.root != a.root || a.owner != nil || b.owner != nil {
		t.Fatal("meet must share the unchanged first input and release both owners")
	}

	a.set(1, runtime.Int(8))
	b.remove(17)
	checkConstFact(t, &joined, 1, runtime.Int(7))
	checkConstFact(t, &joined, 17, runtime.None)
	joined.remove(1)
	joined.set(17, runtime.True)
	checkConstFact(t, &a, 1, runtime.Int(8))
	checkConstFact(t, &a, 17, runtime.None)
	checkConstFact(t, &b, 1, runtime.Int(7))
	checkConstFact(t, &b, 17, nil)
}

func TestConstTableSharedNaN(t *testing.T) {
	a := newConstTable(256)
	nan := runtime.Float(math.Float64frombits(0x7ff8000000000101))
	a.set(256, nan)
	a.set(257, runtime.Duration(5))
	b := a.clone()
	if a.equal(&b) {
		t.Fatal("a shared NaN compared equal")
	}

	joined := a.meet(&b)
	checkConstFact(t, &joined, 256, nil)
	checkConstFact(t, &joined, 257, runtime.Duration(5))
	checkConstFact(t, &a, 256, nan)
	a.set(256, runtime.Float(0))
	b.remove(256)

	if !a.equal(&a) || !b.equal(&joined) || a.root.odd != 0 || b.root.odd != 0 {
		t.Fatal("replacing or removing the last NaN must restore reflexivity")
	}
}

// An absent entry is distinct from a known runtime.None.
func checkConstFact(t *testing.T, table *constTable, reg int, want runtime.Value) {
	t.Helper()

	got, ok := table.lookup(reg)
	if ok != (want != nil) || !sameStoredConst(got, want) {
		t.Fatalf("r%d = %T(%v), present=%t, want %T(%v)", reg, got, got, ok, want, want)
	}
}

// Join equality cannot check NaN payloads or the sign of a stored zero.
func sameStoredConst(got, want runtime.Value) bool {
	if f, ok := want.(runtime.Float); ok {
		g, isFloat := got.(runtime.Float)

		return isFloat && math.Float64bits(float64(g)) == math.Float64bits(float64(f))
	}

	return got == want
}
