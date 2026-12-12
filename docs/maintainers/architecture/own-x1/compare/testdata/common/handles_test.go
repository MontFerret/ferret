package ownx1_test

import (
	"context"
	"fmt"
	"testing"

	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	counts struct {
		opened, closed int
		batch          []*item
	}
	item struct {
		fr.Int
		c    *counts
		done bool
	}
)

func verifyItems(t testing.TB, v fr.Value, c *counts, n int) {
	t.Helper()

	ctx := context.Background()
	rows := v.(fr.List)
	size, err := rows.Length(ctx)
	if err != nil || size != fr.Int(n) || c.opened-c.closed != n {
		t.Fatal("delivery", size, c, err)
	}

	for i := range n {
		row, err := rows.At(ctx, fr.Int(i))
		if err != nil {
			t.Fatal(err)
		}

		val, err := row.(fr.List).At(ctx, 0)
		if err != nil || val.(*item).Int != fr.Int(i+1) || val.(*item).done {
			t.Fatal("unexpected item", i, err)
		}
	}
}

func TestItems(t *testing.T) {
	for _, n := range []int{1, 128} {
		c := &counts{}
		run := handles(t, n, c)

		for range 3 {
			if err := run(func(v fr.Value) { verifyItems(t, v, c, n) }); err != nil {
				t.Fatal(err)
			}
		}

		if c.opened != n*3 || c.closed != n*3 {
			t.Fatal(c)
		}
		t.Logf("n=%d issued=%d closed=%d", n, c.opened, c.closed)
	}
}

func BenchmarkItems(b *testing.B) {
	for _, n := range []int{1, 128} {
		b.Run(fmt.Sprintf("N%d", n), func(b *testing.B) {
			c := &counts{}
			run := handles(b, n, c)
			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				if err := run(nil); err != nil {
					b.Fatal(err)
				}
			}

			b.StopTimer()

			if c.opened != n*b.N || c.closed != c.opened {
				b.Fatal(c)
			}
		})
	}
}
