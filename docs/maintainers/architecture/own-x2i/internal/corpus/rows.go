// Package corpus is shared by the driver and every exported fixture.
package corpus

type Row struct {
	Name, Kind, Route   string
	Groups, Size        int
	Query               string
	Held, Owned, Legacy bool
}

const (
	total   = "RETURN FOR g IN @groups LET n = collections::count(g.items) COLLECT AGGREGATE t = SUM(n) RETURN t"
	reverse = "RETURN FOR g IN @groups RETURN collections::reverse(g.items)"
	project = "RETURN FOR g IN @groups FOR item IN g.items RETURN item.value"
	mixed   = `RETURN FOR u IN @groups
		LET total = collections::count(u.items)
		LET active = (FOR p IN u.items FILTER p.active RETURN p.value)
		FILTER LENGTH(active) > 0
		RETURN [u.id, total, active, collections::reverse(u.events)]`
)

// Rows enumerates the entire application budget, including the two holdouts.
var Rows = []Row{
	{"scan1", "scan", "reuse", 1, 10000, total, false, false, false},
	{"scan10", "scan", "reuse", 10, 1000, total, false, false, false},
	{"scan100", "scan", "reuse", 100, 100, total, false, false, false},
	{"scan1000", "scan", "reuse", 1000, 10, total, false, false, true},
	{"stress10000", "scan", "reuse", 10000, 1, total, false, false, false},
	{"borrow1000", "borrow", "reuse", 1000, 10, total, false, false, false},
	{"measured1000", "measured", "reuse", 1000, 10, total, false, false, false},
	{"reverse100", "reverse", "reuse", 100, 100, reverse, false, false, false},
	{"reverse1000", "reverse", "reuse", 1000, 10, reverse, false, false, false},
	{"project100", "project", "reuse", 100, 100, project, false, false, false},
	{"project1000", "project", "reuse", 1000, 10, project, false, false, false},
	{"fixed", "fixed", "reuse", 0, 0, "RETURN @groups + 1", false, false, true},
	{"native1000", "native", "reuse", 1000, 10, total, false, false, true},
	{"fresh1000", "scan", "fresh", 1000, 10, total, false, false, false},
	{"raw1000", "scan", "raw", 1000, 10, total, false, false, false},
	{"lazy1000", "lazy", "reuse", 1000, 10, total, false, true, false},
	{"refusal", "refusal", "reuse", 1, 10, total, false, true, false},
	{"cleanup", "cleanup", "reuse", 1, 10, total, false, true, false},
	{"heldShort", "scan", "reuse", 1000, 4, total, true, false, false},
	{"heldProjects", "mixed", "reuse", 128, 12, mixed, true, true, false},
}

func Eligible(row Row, arm string) bool {
	switch arm {
	case "B0":
		return row.Legacy
	case "NG", "NC":
		return !row.Owned
	case "G", "C":
		return true
	}

	panic(arm)
}
