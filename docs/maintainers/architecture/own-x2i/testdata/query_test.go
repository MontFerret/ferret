package measure

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/engine"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/pkg/x2fbench/corpus"
)

type query struct {
	row     corpus.Row
	want    []byte
	ctx     context.Context
	eng     *engine.Engine
	plan    *engine.Plan
	session *engine.Session
	machine *vm.VM
	env     *vm.Environment
	fault   error
}

func newQuery(row corpus.Row) *query {
	value, want := inputs(row)
	q := &query{row: row, ctx: context.Background(), want: want}
	src := source.NewAnonymous(row.Query)
	if row.Route == "raw" {
		c, err := compiler.New()
		check(err)
		p, err := c.Compile(q.ctx, src)
		check(err)
		q.machine, err = vm.New(p)
		check(err)
		q.env, err = vm.NewEnvironment([]vm.EnvironmentOption{vm.WithNamespace(stdlib.New()), vm.WithParam("groups", value)})
		check(err)

		return q
	}

	var err error
	q.eng, err = engine.New(engine.WithRuntimeParam("groups", value))
	check(err)
	q.plan, err = q.eng.Compile(q.ctx, src)
	check(err)
	if row.Route == "reuse" {
		q.session, err = q.plan.NewSession(q.ctx)
		check(err)
	}

	switch row.Kind {
	case "refusal":
		q.fault = limitFault
	case "cleanup":
		q.fault = closeFault
	}

	return q
}

func (q *query) close() {
	if q.machine != nil {
		check(q.machine.Close())

		return
	}

	if q.session != nil {
		check(q.session.Close())
	}

	check(q.plan.Close())
	check(q.eng.Close())
}

func (q *query) execute() {
	if q.machine != nil {
		res, err := q.machine.Run(q.ctx, q.env)
		check(err)
		value := res.Root()
		if audit {
			list := value.(r.List)
			n, e := list.Length(q.ctx)
			check(e)
			v, e := list.At(q.ctx, 0)
			check(e)
			if n != 1 || v.String() != "10000" {
				panic("unexpected raw count")
			}
		}

		check(res.Close())

		return
	}

	s := q.session
	if s == nil {
		var err error
		s, err = q.plan.NewSession(q.ctx)
		check(err)
	}

	out, err := s.Run(q.ctx)
	check(err)
	content, err := out.Collect(q.ctx)
	closeErr := out.Close()
	if q.session == nil {
		check(s.Close())
	}

	check(closeErr)
	if q.fault != nil {
		if !errors.Is(err, q.fault) || content != nil {
			panic(fmt.Sprintf("wanted %v without content, got %v, %v", q.fault, err, content))
		}

		return
	}

	check(err)
	if content == nil || len(content.Data) == 0 {
		panic("no JSON")
	}

	if audit && !bytes.Equal(content.Data, q.want) {
		panic(fmt.Sprintf("%s output %.128s want %.128s", q.row.Name, content.Data, q.want))
	}
}
