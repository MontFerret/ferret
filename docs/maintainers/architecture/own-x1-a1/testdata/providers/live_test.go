package providers

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/MontFerret/contrib/modules/web/html/drivers"
	"github.com/MontFerret/contrib/modules/web/html/drivers/cdp"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestCDPFQL(t *testing.T) {
	addr, origin := browser(t)
	const src = "LET page=DOCUMENT(@uri,{driver:'cdp'})\nRETURN QUERY ONE `span` IN page USING css"
	register := func(starts *int) []vm.EnvironmentOption {
		return []vm.EnvironmentOption{
			vm.WithParam("uri", runtime.String(origin+"/probe")),
			produce("document", func(ctx context.Context, op scope, args ...runtime.Value) (runtime.Value, error) {
				if args[0].String() != origin+"/probe" {
					return nil, errors.New("only the local fixture is supported")
				}
				var driver *cdp.Driver
				if mode == "A" {
					create := func() *cdp.Driver {
						return cdp.New(cdp.WithAddress(addr), cdp.WithAllowedOrigins(origin), cdp.WithManagedPageCleanup())
					}
					switch holder := domain(ctx, func() io.Closer { return create() }).(type) {
					case *cdp.Driver:
						driver = holder
					case *pairedLifetime:
						if holder.browser == nil {
							holder.browser = create()
						}
						driver = holder.browser
					default:
						return nil, errProvider
					}
				} else {
					driver = cdp.New(cdp.WithAddress(addr))
				}
				return publish(op, func() (handle, error) {
					(*starts)++
					return driver.Open(ctx, drivers.Params{URL: args[0].String()})
				}, func(h handle) error { return h.Close() })
			}),
		}
	}
	t.Run("overlap", func(t *testing.T) {
		starts := 0
		machine, env := fql(t, src, register(&starts)...)
		first := run(t, machine, env)
		a := first.Root().(drivers.HTMLElement)
		checkElement(t, a, true)
		targets(t, addr, origin, 1)
		second := run(t, machine, env)
		b := second.Root().(drivers.HTMLElement)
		checkElement(t, a, true)
		checkElement(t, b, true)
		targets(t, addr, origin, 2)
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
		checkElement(t, a, false)
		checkElement(t, b, true)
		targets(t, addr, origin, 1)
		if err := machine.Close(); err != nil {
			t.Fatal(err)
		}
		encoded, err := vm.Materialize(second, func(v runtime.Value) (vm.Materialized[string], error) {
			data, err := v.(drivers.HTMLElement).MarshalJSON()
			return vm.Materialized[string]{Value: string(data)}, err
		})
		if err != nil || encoded != `"inside"` {
			t.Fatalf("encoding after VM close: %q %v", encoded, err)
		}
		if err = second.Close(); err != nil {
			t.Fatal(err)
		}
		checkElement(t, b, false)
		targets(t, addr, origin, 0)
		if starts != 2 {
			t.Fatal("incorrect number of page factories")
		}
		t.Logf("%s independent raw results, targets=1/2/1/0, encoded after VM close=%s", mode, encoded)
	})

	mixed := func(t *testing.T, paired bool) {
		starts := 0
		d := &dbProbe{paired: paired}
		options := append(d.registrations(), register(&starts)...)
		query := "LET db=db::sqlite::open({memory:true})\nLET tx=db::sqlite::begin(db)\n" + strings.Replace(src, "RETURN QUERY", "LET el=QUERY", 1) + "\nRETURN [tx,el]"
		machine, env := fql(t, query, options...)
		result, err := machine.Run(t.Context(), env)
		refused := mode == "A" && !paired
		if refused {
			if err == nil || !strings.Contains(err.Error(), errProvider.Error()) || result != nil || starts != 0 {
				t.Fatalf("wrong mixed-domain refusal %v starts=%d", err, starts)
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			if starts != 1 {
				t.Fatal("page was not opened exactly once")
			}
			roots := result.Root().(runtime.List)
			tx, err := roots.At(t.Context(), 0)
			if err != nil || tx != d.txs[0] || !usable(t, d.txs[0]) {
				t.Fatal("transaction not usable while inspecting the element")
			}
			value, err := roots.At(t.Context(), 1)
			if err != nil {
				t.Fatal(err)
			}
			el := value.(drivers.HTMLElement)
			checkElement(t, el, true)
			targets(t, addr, origin, 1)
			if err = result.Close(); err != nil {
				t.Fatal(err)
			}
			checkElement(t, el, false)
		}
		if len(d.dbs) != 1 || len(d.txs) != 1 || usable(t, d.txs[0]) || usable(t, d.dbs[0]) {
			t.Fatal("wrong database lifetime")
		}
		targets(t, addr, origin, 0)
		t.Logf("%s SQL plus page starts=%d refused=%v paired=%v DB and tx retired, targets=0", mode, starts, refused, paired)
	}
	t.Run("mixed", func(t *testing.T) { mixed(t, false) })
	if mode == "A" {
		t.Run("mixed_fixed_pair", func(t *testing.T) { mixed(t, true) })
	}
}
