// Package bench holds the OWN.X2c measurements. This file is built against
// both the unmodified baseline module and the patched export: the same
// programs, the same caller, the caller's own context.
package bench

import (
	"context"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/fixture"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/harness"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/sdkx"
)

type (
	// res is a zero-size resource, so that every measured allocation is
	// ownership bookkeeping and not the resource.
	res struct{}

	conn struct {
		r *res
	}

	cursorSource struct {
		rows int
	}

	cursor struct {
		rows int
		pos  int
	}
)

func (*res) Close() error { return nil }

func openRes(context.Context) (*res, error) { return &res{}, nil }

func (c *conn) String() string      { return "conn" }
func (c *conn) Copy() runtime.Value { return c }
func (c *conn) Hash() uint64        { return 1 }

func (s *cursorSource) String() string      { return "cursor-source" }
func (s *cursorSource) Copy() runtime.Value { return s }
func (s *cursorSource) Hash() uint64        { return 2 }

// Iterate opens a fresh cursor with the released signature.
func (s *cursorSource) Iterate(ctx context.Context) (runtime.Iterator, error) {
	if _, err := sdkx.Acquire(ctx, openRes); err != nil {
		return nil, err
	}

	return &cursor{rows: s.rows}, nil
}

func (c *cursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if c.pos >= c.rows {
		return runtime.None, runtime.None, io.EOF
	}

	c.pos++

	return runtime.NewInt(c.pos), runtime.NewInt(c.pos - 1), nil
}

func acquiring(fns runtime.FunctionDefs) {
	fns.A1().
		Add("ACQ", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
			r, err := sdkx.Acquire(ctx, openRes)
			if err != nil {
				return runtime.None, err
			}

			return &conn{r: r}, nil
		}).
		Add("CURSOR", func(_ context.Context, rows runtime.Value) (runtime.Value, error) {
			n, _ := runtime.ToInt(context.Background(), rows)

			return &cursorSource{rows: int(n)}, nil
		})
}

var programs = []struct {
	name    string
	query   string
	managed bool // acquires; runs only where the VM provides the authority
}{
	{"return-constant", `RETURN 1`, false},
	{"native-128", `FOR x IN 1..128 RETURN PROBE(x)`, false},
	{"capability-128", `LET p = PROVIDER() FOR x IN 1..128 RETURN p.app`, false},
	{"loop-128", `RETURN (FOR x IN 1..128 RETURN x)`, false},
	{"nested-16x8", `RETURN (FOR a IN 1..16 FOR b IN 1..8 RETURN b)`, false},
	{"count-lent-128", `RETURN COUNT(LENT(128))`, false},
	{"to-array-lent-128", `RETURN LENGTH(TO_ARRAY(LENT(128)))`, false},
	{"reverse-lent-128", `RETURN LENGTH(REVERSE(TO_ARRAY(LENT(128))))`, false},
	{"acquire-1", `RETURN ACQ(1)`, true},
	{"acquire-16-of-128", `FOR x IN 1..128 RETURN x <= 16 ? ACQ(x) : PROBE(x)`, true},
	{"acquire-128-of-128", `FOR x IN 1..128 RETURN ACQ(x)`, true},
	{"fresh-cursor-8", `FOR x IN CURSOR(8) RETURN x`, true},
	{"fresh-cursors-16x8", `FOR a IN 1..16 FOR b IN CURSOR(8) RETURN b`, true},
}

func BenchmarkProgram(b *testing.B) {
	for _, p := range programs {
		if p.managed && !sdkx.Patched {
			continue
		}

		b.Run(p.name, func(b *testing.B) {
			w := fixture.NewWorld()

			m, err := harness.Compile(p.query, nil, w.Register, acquiring)
			if err != nil {
				b.Fatal(err)
			}

			ctx := context.Background()

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				r, err := m.Run(ctx)
				if err != nil {
					b.Fatal(err)
				}

				if err := r.Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
