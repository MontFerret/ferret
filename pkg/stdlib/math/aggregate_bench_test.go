package math_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/math"
)

var aggregateBenchmarkResult runtime.Value

func BenchmarkMathAggregates(b *testing.B) {
	functions := []struct {
		call func(runtime.CallContext, runtime.Value) (runtime.Value, error)
		name string
	}{
		{name: "sum", call: math.Sum},
		{name: "average", call: math.Average},
		{name: "min", call: math.Min},
		{name: "max", call: math.Max},
		{name: "variance_population", call: math.PopulationVariance},
		{name: "variance_sample", call: math.SampleVariance},
		{name: "stddev_population", call: math.StandardDeviationPopulation},
		{name: "stddev_sample", call: math.StandardDeviationSample},
		{name: "median", call: math.Median},
		{name: "percentile", call: func(ctx runtime.CallContext, value runtime.Value) (runtime.Value, error) {
			return math.Percentile(ctx, value, runtime.Int(50), runtime.String("interpolation"))
		}},
	}

	for _, size := range []int{16, 1024} {
		values := make([]runtime.Value, size)
		for idx := range values {
			value := (idx * 37) % size
			if idx%2 == 0 {
				values[idx] = runtime.Int(value)
			} else {
				values[idx] = runtime.Float(value) + 0.5
			}
		}

		array := runtime.NewArrayWith(values...)
		for _, host := range []bool{false, true} {
			var source runtime.List = array
			if host {
				source = &struct{ runtime.List }{array}
			}

			for _, fn := range functions {
				b.Run(fmt.Sprintf("%s/%d/host=%t", fn.name, size, host), func(b *testing.B) {
					ctx := runtime.NewDirectCallContext(context.Background())
					b.ReportAllocs()
					b.ResetTimer()

					for b.Loop() {
						result, err := fn.call(ctx, source)
						if err != nil {
							b.Fatal(err)
						}

						aggregateBenchmarkResult = result
					}
				})
			}
		}
	}
}

func BenchmarkCanonicalMathAggregates(b *testing.B) {
	functions := canonicalAggregateCases(b)
	for _, size := range []int{16, 1024} {
		values := make([]runtime.Value, size)
		for index := range values {
			value := (index * 37) % size
			values[index] = runtime.Int(value)
			if index%2 != 0 {
				values[index] = runtime.Float(value) + 0.5
			}
		}
		array := runtime.NewArrayWith(values...)
		for _, host := range []bool{false, true} {
			var source runtime.List = array
			if host {
				source = &struct{ runtime.List }{array}
			}
			for _, fn := range functions {
				b.Run(fmt.Sprintf("%s/%d/host=%t", fn.name, size, host), func(b *testing.B) {
					ctx := runtime.NewDirectCallContext(context.Background())
					b.ReportAllocs()
					b.ResetTimer()
					for b.Loop() {
						result, err := fn.call(ctx, source)
						if err != nil {
							b.Fatal(err)
						}

						aggregateBenchmarkResult = result
					}
				})
			}
		}
	}
}
