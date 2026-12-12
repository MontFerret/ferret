package providers

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	sqlite "github.com/MontFerret/contrib/modules/db/sqlite/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func usable(t *testing.T, h runtime.Queryable) bool {
	t.Helper()
	_, err := h.Query(t.Context(), runtime.Query{Kind: "sql", Expression: "SELECT 1"})
	return err == nil
}

func TestSQLite(t *testing.T) {
	// Keep the BeginTx context live through all assertions. Otherwise
	// database/sql could roll back on cancellation and mask a leaked duty.
	for _, loan := range []bool{false, true} {
		for _, exit := range []string{"discard", "failure", "commit", "return"} {
			t.Run(fmt.Sprintf("loan=%t/%s", loan, exit), func(t *testing.T) {
				uri := "file:xa1?mode=memory&cache=shared"
				observer, err := sql.Open("sqlite", uri)
				if err != nil {
					t.Fatal(err)
				}
				defer observer.Close()
				if _, err = observer.ExecContext(t.Context(), "CREATE TABLE proof (n INTEGER)"); err != nil {
					t.Fatal(err)
				}

				d := &dbProbe{}
				defer func() {
					for _, tx := range d.txs {
						_ = tx.Close()
					}
					for _, db := range d.dbs {
						_ = db.Close()
					}
				}()
				options := d.registrations()
				src := "LET db = db::sqlite::open({uri: @uri})\n"
				var db *sqlite.Connection
				if loan {
					db, err = sqlite.Open(t.Context(), sqlite.OpenOptions{URI: &uri})
					if err != nil {
						t.Fatal(err)
					}
					defer db.Close()
					src = "LET db = @loan\n"
					options = append(options, vm.WithParam("loan", db))
				} else {
					options = append(options, vm.WithParam("uri", runtime.String(uri)))
				}
				src += "LET tx = db::sqlite::begin(db)\nLET written = QUERY ONE `INSERT INTO proof VALUES(1)` IN tx USING sql_exec\n"
				switch exit {
				case "return":
					src += "RETURN tx"
				case "discard":
					src += "RETURN 7"
				case "commit":
					src += "db::sqlite::commit(tx)\nRETURN 7"
				case "failure":
					src += "RETURN QUERY `SELECT * FROM missing` IN tx USING sql"
				}
				machine, env := fql(t, src, options...)
				result, err := machine.Run(t.Context(), env)
				if exit == "failure" {
					if result != nil || err == nil || !strings.Contains(err.Error(), "no such table: missing") {
						t.Fatalf("expected SQL failure, got %v", err)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					if exit == "return" {
						tx := result.Root().(*sqlite.Transaction)
						if !usable(t, tx) {
							t.Fatal("raw transaction not usable")
						}
						rows, err := tx.Query(t.Context(), runtime.Query{Kind: "sql", Expression: "SELECT n FROM proof"})
						if err != nil || rows.String() != `[{"n":1}]` {
							t.Fatalf("uncommitted rows %v %v", rows, err)
						}
					} else if result.Root() != runtime.Int(7) {
						t.Fatalf("answer=%v", result.Root())
					}
					if err = result.Close(); err != nil {
						t.Fatal(err)
					}
				}
				if !loan {
					db = d.dbs[0]
				}
				if len(d.txs) != 1 || usable(t, d.txs[0]) || usable(t, db) != loan {
					t.Fatal("wrong database or transaction state")
				}
				var count int
				if err = observer.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM proof").Scan(&count); err != nil {
					t.Fatal(err)
				}
				want := 0
				if exit == "commit" {
					want = 1
				}
				if count != want {
					t.Fatalf("observer saw %d rows", count)
				}
				if _, err = observer.ExecContext(t.Context(), "INSERT INTO proof VALUES(2)"); err != nil {
					t.Fatal(err)
				}
				if mode != "stock" {
					if (loan && d.dbCloses != 0) || (!loan && d.dbCloses != 1) {
						t.Fatal("wrong DB close calls")
					}
					txCloses := 1
					if mode == "A" && !loan {
						txCloses = 0
					}
					if d.txCloses != txCloses {
						t.Fatal("wrong tx close calls")
					}
				}
				t.Logf("%s committed=%d observer_write=ok db_live=%v tx_live=false adapter_close(db/tx)=%d/%d SQL_domain_roots=%d", mode, count, loan, d.dbCloses, d.txCloses, d.entries)
			})
		}
	}
}

func TestSQLiteOverlap(t *testing.T) {
	d := &dbProbe{}
	machine, env := fql(t, "LET db=db::sqlite::open({memory:true})\nRETURN db::sqlite::begin(db)", d.registrations()...)
	first := run(t, machine, env)
	second := run(t, machine, env)
	for _, tx := range d.txs {
		if !usable(t, tx) {
			t.Fatal("reuse invalidated a transaction")
		}
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if usable(t, d.txs[0]) || usable(t, d.dbs[0]) || !usable(t, d.txs[1]) {
		t.Fatal("ownership crossed executions")
	}
	if err := machine.Close(); err != nil {
		t.Fatal(err)
	}
	if !usable(t, d.txs[1]) {
		t.Fatal("VM close invalidated result")
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if usable(t, d.txs[1]) || usable(t, d.dbs[1]) {
		t.Fatal("second DB still usable")
	}
	t.Logf("%s two independent transactions, adapter_close(db/tx)=%d/%d SQL_domain_roots=%d", mode, d.dbCloses, d.txCloses, d.entries)
}

// A shared memory database disappears at last physical connection close.
// Reopen under the same URI only after the release under test.
func hasTable(t *testing.T, uri string) bool {
	t.Helper()
	observer, err := sql.Open("sqlite", uri)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	var n int
	if err = observer.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM sqlite_master WHERE name='sentinel'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func TestSQLiteLastConnection(t *testing.T) {
	for _, path := range []string{"loan", "echo", "owned", "aliased"} {
		t.Run(path, func(t *testing.T) {
			uri := "file:xa1-" + path + "?mode=memory&cache=shared"
			d := &dbProbe{}
			opts := d.registrations()
			var db *sqlite.Connection
			var src string
			const create = "CREATE TABLE sentinel (n INTEGER)"
			loan := path == "loan" || path == "echo"
			if loan {
				var err error
				db, err = sqlite.Open(t.Context(), sqlite.OpenOptions{URI: &uri})
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				if _, err = db.Query(t.Context(), runtime.Query{Kind: "sql_exec", Expression: create}); err != nil {
					t.Fatal(err)
				}
				opts = append(opts, vm.WithParam("db", db), vm.WithFunction("echo", func(_ runtime.CallContext, a ...runtime.Value) (runtime.Value, error) { return a[0], nil }))
				src = "RETURN @db"
				if path == "echo" {
					src = "RETURN echo(@db)"
				}
			} else {
				opts = append(opts, vm.WithParam("uri", runtime.String(uri)))
				src = "LET db=db::sqlite::open({uri:@uri})\nLET created=QUERY ONE `" + create + "` IN db USING sql_exec\n"
				if path == "owned" {
					src += "RETURN db"
				} else {
					src += "RETURN [db,{nested:db}]"
				}
			}
			machine, env := fql(t, src, opts...)
			result := run(t, machine, env)
			if !loan {
				db = d.dbs[0]
				defer db.Close()
			}
			if path == "aliased" {
				v, err := result.Root().(runtime.List).At(t.Context(), 0)
				if err != nil || v != db {
					t.Fatal("missing alias")
				}
			} else if result.Root() != db {
				t.Fatal("identity lost")
			}
			if !usable(t, db) || !hasTable(t, uri) {
				t.Fatal("missing live SQLite handle")
			}
			if err := result.Close(); err != nil {
				t.Fatal(err)
			}
			alive := usable(t, db)
			table := hasTable(t, uri)
			t.Logf("%s %s usable_after_raw_close=%t physical_table_after_raw_close=%t", mode, path, alive, table)
			wantLive := loan
			if mode == "stock" {
				// Characterize both known errors independently of the target.
				wantLive = path == "loan" || path == "aliased"
			}
			if alive != table || alive != wantLive {
				t.Fatal("unexpected physical lifetime")
			}
			if err := machine.Close(); err != nil || hasTable(t, uri) != wantLive {
				t.Fatal("VM close changed the post-result lifetime")
			}
			if err := db.Close(); err != nil || hasTable(t, uri) {
				t.Fatal("shared database survived explicit host cleanup")
			}
		})
	}
}
