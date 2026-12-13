// Package bench holds the OWN.X2d workloads: FQL programs and cheap host
// values that run unchanged against every experimental build. Nothing in this
// file acquires a resource, so it compiles against the unmodified baseline.
package bench

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// hostList is a borrowed host collection: an Iterable that is not one of
	// Ferret's own collection types and acquires nothing.
	hostList struct {
		items []runtime.Value
	}

	hostIter struct {
		items []runtime.Value
		pos   int
	}

	// hostDest is a host list whose factory builds destinations of its own
	// family. It stands for an externally backed collection whose backing
	// needs no release.
	hostDest struct {
		*runtime.Array
	}

	// provider is a host value with ordinary capability methods.
	provider struct {
		name runtime.Value
	}
)

var (
	_ runtime.Iterable      = (*hostList)(nil)
	_ runtime.List          = (*hostDest)(nil)
	_ runtime.KeyReadable   = (*provider)(nil)
	_ runtime.IndexReadable = (*provider)(nil)
	_ runtime.Measurable    = (*provider)(nil)
)

func newHostList(n int) *hostList {
	l := &hostList{items: make([]runtime.Value, n)}

	for i := range l.items {
		l.items[i] = runtime.NewInt(i + 1)
	}

	return l
}

func (l *hostList) String() string      { return "hostList" }
func (l *hostList) Hash() uint64        { return 1 }
func (l *hostList) Copy() runtime.Value { return l }

func (l *hostList) Iterate(context.Context) (runtime.Iterator, error) {
	return &hostIter{items: l.items}, nil
}

func (it *hostIter) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if it.pos >= len(it.items) {
		return runtime.None, runtime.None, io.EOF
	}

	it.pos++

	return it.items[it.pos-1], runtime.NewInt(it.pos - 1), nil
}

func newHostDest(n int) *hostDest {
	d := &hostDest{Array: runtime.NewArray(n)}

	for i := 1; i <= n; i++ {
		_ = d.Array.Append(context.Background(), runtime.NewInt(i))
	}

	return d
}

func (d *hostDest) New(context.Context) (runtime.List, error) {
	return &hostDest{Array: runtime.NewArray(8)}, nil
}

func (d *hostDest) Copy() runtime.Value { return d }

func (p *provider) String() string      { return "provider" }
func (p *provider) Hash() uint64        { return 2 }
func (p *provider) Copy() runtime.Value { return p }

func (p *provider) Get(context.Context, runtime.Value) (runtime.Value, error) {
	return p.name, nil
}

func (p *provider) At(_ context.Context, idx runtime.Int) (runtime.Value, error) {
	return idx, nil
}

func (p *provider) Length(context.Context) (runtime.Int, error) {
	return 7, nil
}

// Register installs the resource-free host functions.
func Register(fns runtime.FunctionDefs) {
	fns.A0().
		Add("PROV", func(context.Context) (runtime.Value, error) {
			return &provider{name: runtime.NewString("p")}, nil
		})

	fns.A1().
		Add("NOOP", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			return arg, nil
		}).
		Add("HLIST", func(_ context.Context, n runtime.Value) (runtime.Value, error) {
			return newHostList(intOf(n)), nil
		}).
		Add("HDEST", func(_ context.Context, n runtime.Value) (runtime.Value, error) {
			return newHostDest(intOf(n)), nil
		})

	fns.A2().
		Add("ADD2", func(_ context.Context, a, b runtime.Value) (runtime.Value, error) {
			return runtime.NewInt(intOf(a) + intOf(b)), nil
		})

	fns.Var().
		Add("VSUM", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
			sum := 0

			for _, arg := range args {
				sum += intOf(arg)
			}

			return runtime.NewInt(sum), nil
		})
}

func intOf(v runtime.Value) int {
	if i, ok := v.(runtime.Int); ok {
		return int(i)
	}

	return 0
}

func ints(n int) runtime.Value {
	arr := runtime.NewArray(n)

	for i := 1; i <= n; i++ {
		_ = arr.Append(context.Background(), runtime.NewInt(i))
	}

	return arr
}
