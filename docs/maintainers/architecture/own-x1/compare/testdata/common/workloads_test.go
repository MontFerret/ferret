package ownx1_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type workload struct {
	name  string
	query string
	want  string
}

func ordinary() []workload {
	return []workload{
		{"Scalar", "RETURN 42", "42"},
		{"FreshVM", "RETURN 42", "42"},
		{"Loop", "RETURN (FOR i IN 1..128 RETURN i * 2)", series(128, 2)},
		{"UDF", "FUNC twice(x) => x * 2\nRETURN (FOR i IN 1..128 RETURN twice(i))", series(128, 2)},
		{"Host", "RETURN (FOR i IN 1..128 RETURN ECHOX(i))", series(128, 1)},
		{"Fixed", "RETURN (FOR i IN 1..128 RETURN FIXEDX(i))", series(128, 1)},
		{"Deep", "RETURN " + strings.Repeat("[", 64) + "ECHOX(1)" + strings.Repeat("]", 64), strings.Repeat("[", 64) + "1" + strings.Repeat("]", 64)},
	}
}

func series(n, multiplier int) string {
	numbers := make([]string, n)

	for i := range numbers {
		numbers[i] = fmt.Sprint((i + 1) * multiplier)
	}

	return "[" + strings.Join(numbers, ",") + "]"
}

func echo(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
	return args[0], nil
}

func fixed(_ context.Context, v runtime.Value) (runtime.Value, error) {
	return v, nil
}

func TestOrdinary(t *testing.T) {
	for _, w := range ordinary() {
		t.Run(w.name, func(t *testing.T) {
			run := plain(t, w)

			for trial := 0; trial < 3; trial++ {
				var got string
				err := run(func(v runtime.Value) {
					got = render(t, v)
				})
				if err != nil || got != w.want {
					t.Fatalf("output %q want %q err %v", got, w.want, err)
				}
			}
		})
	}
}

func BenchmarkOrdinary(b *testing.B) {
	for _, w := range ordinary() {
		b.Run(w.name, func(b *testing.B) {
			run := plain(b, w)
			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				if err := run(nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func render(t *testing.T, v runtime.Value) string {
	t.Helper()

	list, ok := v.(runtime.List)
	if !ok {
		return v.String()
	}

	ctx := context.Background()
	size, err := list.Length(ctx)
	if err != nil {
		t.Fatal(err)
	}

	values := make([]string, size)

	for i := range values {
		child, err := list.At(ctx, runtime.Int(i))
		if err != nil {
			t.Fatal(err)
		}

		values[i] = render(t, child)
	}

	return "[" + strings.Join(values, ",") + "]"
}
