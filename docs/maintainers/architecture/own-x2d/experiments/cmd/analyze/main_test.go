package main

import "testing"

func TestSign(t *testing.T) {
	for _, item := range []struct {
		up, n int
		want  float64
	}{
		{0, 0, 1}, {0, 16, 1}, {16, 16, 1.0 / 65536}, {15, 16, 17.0 / 65536}, {1, 2, .75},
	} {
		if got := sign(item.up, item.n); got != item.want {
			t.Fatalf("sign(%d,%d) = %v", item.up, item.n, got)
		}
	}
}

func TestPairedChange(t *testing.T) {
	var a, b []sample
	for i := range 16 {
		base := float64(i + 1)
		next := base
		if i < 15 {
			next *= 2
		}
		a = append(a, sample{next, 80, 2})
		b = append(b, sample{base, 16, 1})
	}
	row := compare("probe", a, b)
	if row.n != 15 || row.up != 15 || row.p != 1.0/32768 || row.percent != 100 || row.delta != 7.5 || row.bytes != 64 || row.allocs != 1 {
		t.Fatal(row)
	}
}
