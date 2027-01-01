package measure

import (
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/pkg/x2fbench/corpus"
	"testing"
)

func resetWork() {
	lifetime.Stats = lifetime.Work{}
}

func verifyWork(t *testing.T, row corpus.Row) {
	w := lifetime.Stats
	t.Logf("ownership %s %+v", row.Name, w)
	g := row.Groups
	var helpers, guards int
	switch row.Kind {
	case "scan", "borrow", "reverse", "refusal", "cleanup", "lazy":
		helpers = g
	case "project":
		guards = g
	case "mixed":
		helpers, guards = g+g-(g+6)/7, g
	}

	embedded := guards
	if !lifetime.Automatic {
		embedded, helpers = 0, 0
	}

	roots := 2
	if row.Route == "raw" || row.Kind == "refusal" || row.Kind == "cleanup" {
		roots = 1
	}

	if w.Roots != roots || w.Helpers != helpers || w.Guards != guards || w.Embedded != embedded {
		t.Fatalf("expected %d roots %d helpers %d guards %d entries", roots, helpers, guards, embedded)
	}

	if !row.Owned && (w.Accounts != 0 || w.Nodes != 0 || w.RootLocks != 0) {
		t.Fatal("an acquisition-free path activated or locked the account")
	}

	if row.Name == "fixed" {
		t.Logf("bytes %v", vm.Sizes())
	}
}
