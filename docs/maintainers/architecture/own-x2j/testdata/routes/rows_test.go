package runtime_test

import (
	"context"
	"io"
	"testing"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
)

// One cursor, one physical backing. Only the provider knows the row shares storage.
type jParent struct {
	data                                    []byte
	refs, peak, starts, leases, reads, uses int
	order                                   string
	open                                    func(context.Context) (r.Iterator, error)
	lease                                   func(context.Context) (r.Value, error)
}
type jRow struct {
	r.Value
	parent *jParent
}

func (v *jRow) read() string {
	if v == nil {
		return ""
	}
	v.parent.uses++
	return string(v.parent.data)
}
func (p *jParent) Iterate(c context.Context) (r.Iterator, error) { return p.open(c) }
func (p *jParent) start() {
	p.starts++
	p.data = []byte("row")
	p.refs = 1
	p.peak = 1
}
func (p *jParent) release(name string) error {
	p.order += name
	p.refs--
	if p.refs == 0 {
		p.data = nil
	}
	return nil
}
func (p *jParent) Close() error { return p.release("C") }
func (p *jParent) Next(c context.Context) (r.Value, r.Value, error) {
	if p.reads > 0 {
		return nil, nil, io.EOF
	}
	p.reads++
	if p.lease != nil {
		v, err := p.lease(c)
		return v, r.Int(0), err
	}
	return &jRow{r.Int(7), p}, r.Int(0), nil
}
func (p *jParent) short(t *testing.T, c context.Context) (*jRow, error) {
	var out *jRow
	err := r.ForEach(c, p, func(_ context.Context, x, _ r.Value) (r.Boolean, error) {
		out = x.(*jRow)
		if out.read() != "row" {
			t.Fatal("unreadable during traversal")
		}
		return false, nil
	})
	t.Logf("after first-row stop starts=%d leases=%d peakRefs=%d refs=%d next=%d uses=%d order=%s escaped=%t data=%q err=%v", p.starts, p.leases, p.peak, p.refs, p.reads, p.uses, p.order, out != nil, p.data, err)
	return out, err
}
