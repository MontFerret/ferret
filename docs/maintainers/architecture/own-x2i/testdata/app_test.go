package measure

import (
	"crypto/sha256"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/x2fbench/corpus"
)

func BenchmarkApp(b *testing.B) {
	for _, row := range corpus.Rows {
		if !corpus.Eligible(row, buildArm) {
			continue
		}

		b.Run(row.Name, func(b *testing.B) {
			q := newQuery(row)
			defer q.close()
			q.execute()
			b.ReportAllocs()
			for b.Loop() {
				q.execute()
			}
		})
	}
}

func TestAppAudit(t *testing.T) {
	if !audit {
		t.Skip("audit binary only")
	}

	for _, row := range corpus.Rows {
		if !corpus.Eligible(row, buildArm) {
			continue
		}

		t.Run(row.Name, func(t *testing.T) {
			q := newQuery(row)
			defer q.close()
			for range 2 {
				physical = appCounts{}
				resetWork()
				q.execute()
				want := expectedCounts(row)
				if physical != want {
					t.Errorf("physical %+v want %+v", physical, want)
				}

				verifyWork(t, row)
			}

			t.Logf("checked %s bytes=%d expectedDigest=%x physical=%+v", row.Name, len(q.want), sha256.Sum256(q.want), physical)
		})
	}
}

func expectedCounts(row corpus.Row) appCounts {
	g, n := row.Groups, row.Groups*row.Size
	c := appCounts{Iterations: g, Reads: n, Nexts: g + n}
	switch row.Kind {
	case "fixed", "native":
		return appCounts{}
	case "borrow":
		c.Loans = g
	case "measured":
		return appCounts{Lengths: g}
	case "reverse":
		return appCounts{News: g, Lengths: g, SourceReads: n, Appends: n, EncodedLists: g, DestinationReads: n}
	case "refusal":
		return appCounts{Iterations: 1, Nexts: 1, Requests: 257, Starts: 256, Opens: 256, Peak: 256, Releases: 256}
	case "cleanup", "lazy", "mixed":
		if row.Kind == "mixed" {
			kept := g - (g+6)/7
			c.Iterations, c.Nexts, c.Reads = 2*g, 2*(n+g), 2*n
			c.News, c.Lengths, c.EncodedLists = kept, kept, kept
			c.SourceReads, c.Appends, c.DestinationReads = 3*kept, 3*kept, 3*kept
		}

		c.Requests, c.Starts, c.Opens, c.Releases = c.Iterations, c.Iterations, c.Iterations, c.Iterations
		c.Peak = 1
		if row.Kind == "cleanup" {
			c.Failures = 1
		}
	}

	return c
}
