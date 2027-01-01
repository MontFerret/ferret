package lifetime

type Work struct {
	Roots, Helpers, Guards, Embedded, Lookups, RootLocks, ResultLocks, Accounts, Nodes int
}

var Stats Work
