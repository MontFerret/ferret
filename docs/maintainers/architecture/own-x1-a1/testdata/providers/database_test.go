package providers

import (
	"context"
	"errors"
	"io"

	sqlite "github.com/MontFerret/contrib/modules/db/sqlite/core"
	"github.com/MontFerret/contrib/modules/web/html/drivers/cdp"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	dbProbe struct {
		dbs                         []*sqlite.Connection
		txs                         []*sqlite.Transaction
		dbCloses, txCloses, entries int
		paired                      bool
	}

	// One SQLite-specific parent. Owned connections already know their
	// children. Transactions under borrowed connections need separate roots.
	sqlLifetime struct {
		probe  *dbProbe
		dbs    []*sqlite.Connection
		txs    []*sqlite.Transaction
		starts int
	}

	// The application knows these two providers in advance. This control
	// keeps the same externally visible lifetime and assumes SQLite opens first.
	pairedLifetime struct {
		sql     *sqlLifetime
		browser *cdp.Driver
	}
)

func (p *pairedLifetime) Close() error {
	var err error
	if p.browser != nil {
		err = p.browser.Close()
	}
	return errors.Join(err, p.sql.Close())
}

func (d *sqlLifetime) Close() error {
	var err error
	for _, tx := range d.txs {
		err = errors.Join(err, d.probe.release(tx))
	}
	for _, db := range d.dbs {
		err = errors.Join(err, d.probe.release(db))
	}
	return err
}

func (d *dbProbe) release(h handle) error {
	switch h.(type) {
	case *sqlite.Connection:
		d.dbCloses++
	case *sqlite.Transaction:
		d.txCloses++
	}
	return h.Close()
}

func (d *dbProbe) provider(ctx context.Context) (*sqlLifetime, error) {
	if mode != "A" {
		return nil, nil
	}
	parent := domain(ctx, func() io.Closer {
		sql := &sqlLifetime{probe: d}
		if d.paired {
			return &pairedLifetime{sql: sql}
		}
		return sql
	})
	owner, _ := parent.(*sqlLifetime)
	if pair, ok := parent.(*pairedLifetime); ok {
		owner = pair.sql
	}
	if owner == nil {
		return nil, errProvider
	}
	// Conservative serial ceiling including child starts, with no refunds.
	if owner.starts >= 256 {
		return nil, errors.New("provider full")
	}
	owner.starts++
	return owner, nil
}

func (d *dbProbe) open(ctx context.Context, op scope, args ...runtime.Value) (runtime.Value, error) {
	options, err := sqlite.DecodeOpenOptions(ctx, args[0])
	if err != nil {
		return nil, err
	}
	owner, err := d.provider(ctx)
	if err != nil {
		return nil, err
	}
	return publish(op, func() (handle, error) {
		db, err := sqlite.OpenWithPolicy(ctx, options, sqlite.MemoryOnlyOpenPolicy())
		if err != nil {
			return nil, err
		}
		d.dbs = append(d.dbs, db)
		if owner != nil {
			owner.dbs = append(owner.dbs, db)
			d.entries++
		}
		return db, nil
	}, d.release)
}

func (d *dbProbe) begin(ctx context.Context, op scope, args ...runtime.Value) (runtime.Value, error) {
	db := args[0].(*sqlite.Connection)
	owner, err := d.provider(ctx)
	if err != nil {
		return nil, err
	}
	return publish(op, func() (handle, error) {
		tx, err := db.Begin(ctx)
		if err != nil {
			return nil, err
		}
		d.txs = append(d.txs, tx)
		if owner != nil {
			for _, parent := range owner.dbs {
				if parent == db {
					return tx, nil
				}
			}
			owner.txs = append(owner.txs, tx)
			d.entries++
		}
		return tx, nil
	}, d.release)
}

func (d *dbProbe) registrations() []vm.EnvironmentOption {
	return []vm.EnvironmentOption{
		produce("db::sqlite::open", d.open),
		produce("db::sqlite::begin", d.begin),
		vm.WithFunction("db::sqlite::commit", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
			return runtime.True, args[0].(*sqlite.Transaction).Commit()
		}),
	}
}
