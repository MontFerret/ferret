package measure

import (
	"encoding/json"
	"errors"
	"slices"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/x2fbench/corpus"
)

var closeFault = errors.New("fixture page release")

// Inputs are ordinary runtime values. Host streams embed only Value so that
// COUNT has no promoted Length. Every input can be reused after disposal.
func inputs(row corpus.Row) (r.Value, []byte) {
	if row.Kind == "fixed" {
		return r.Int(17), []byte("18")
	}

	groups := make([]r.Value, row.Groups)
	var answer []any
	for g := range groups {
		data := make([]r.Value, row.Size)
		ids := make([]int, row.Size)
		var active []int
		for i := range data {
			k := g*row.Size + i
			ids[i] = k
			data[i] = r.Int(k)
			switch row.Kind {
			case "project":
				data[i] = r.NewObjectWith(map[string]r.Value{"value": r.Int(k)})
				answer = append(answer, k)
			case "mixed":
				on := g%7 != 0 && i%3 == 0
				data[i] = r.NewObjectWith(map[string]r.Value{"value": r.Int(k), "active": r.Boolean(on)})
				if on {
					active = append(active, k)
				}
			}
		}

		s := &stream{Value: r.Int(g), data: data}
		group := r.NewObjectOf(3)
		var items r.Value = s
		switch row.Kind {
		case "borrow":
			s.loan = &scanCursor{data: data}
		case "measured":
			items = measuredStream{s}
		case "native":
			items = r.NewArrayOf(data)
		case "reverse":
			items = &eventList{Array: r.NewArrayOf(data)}
			slices.Reverse(ids)
			answer = append(answer, ids)
		case "mixed":
			items = newTable(s, row.Kind)
			group.SetString("id", r.Int(g))
			events := r.NewArrayWith(r.Int(g), r.Int(g+1), r.Int(g+2))
			group.SetString("events", &eventList{Array: events})
			if len(active) > 0 {
				answer = append(answer, []any{g, row.Size, active, []int{g + 2, g + 1, g}})
			}
		case "lazy", "refusal", "cleanup":
			items = newTable(s, row.Kind)
		}

		group.SetString("items", items)
		groups[g] = group
	}

	if row.Kind == "refusal" || row.Kind == "cleanup" {
		return r.NewArrayOf(groups), nil
	}

	if answer == nil {
		answer = []any{row.Groups * row.Size}
	}

	raw, err := json.Marshal(answer)
	check(err)

	return r.NewArrayOf(groups), raw
}
