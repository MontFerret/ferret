//go:build !ownx2c_patched

package tier1

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/fixture"
)

// leasedPool is a provider that keeps a dependency valid on its own: a
// transaction holds a lease on its connection's backend, so releasing the
// connection's grant cannot close the backend under a live or pending child.
type (
	leasedPool struct {
		physical               *fixture.Handle
		w                      *fixture.World
		leases                 int
		rollbackSawOpenBackend atomic.Int32
		mu                     sync.Mutex
	}

	leasedConn struct {
		pool *leasedPool
		once sync.Once
	}

	leasedTx struct {
		pool *leasedPool
		once sync.Once
	}
)

func newLeasedPool(w *fixture.World) *leasedPool {
	return &leasedPool{w: w}
}

func (p *leasedPool) open(ctx context.Context) (*leasedConn, error) {
	h, err := p.w.Open("backend")(ctx)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	p.physical = h
	p.leases = 1
	p.mu.Unlock()

	return &leasedConn{pool: p}, nil
}

func (p *leasedPool) begin(*leasedConn) *leasedTx {
	p.mu.Lock()
	p.leases++
	p.mu.Unlock()

	return &leasedTx{pool: p}
}

func (p *leasedPool) drop() error {
	p.mu.Lock()
	p.leases--
	last := p.leases == 0
	p.mu.Unlock()

	if last {
		return p.physical.Close()
	}

	return nil
}

func (c *leasedConn) Close() (err error) {
	c.once.Do(func() { err = c.pool.drop() })

	return err
}

// Close rolls the transaction back, which needs the backend.
func (t *leasedTx) Close() (err error) {
	t.once.Do(func() {
		if t.pool.physical.Use() == nil {
			t.pool.rollbackSawOpenBackend.Add(1)
		}

		err = t.pool.drop()
	})

	return err
}
