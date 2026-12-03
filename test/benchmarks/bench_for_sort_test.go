package benchmarks_test

import (
	"testing"
)

const sortQuery = `
LET strs = ["foo", "bar", "qaz", "abc"]

RETURN FOR s IN strs
	SORT s + "1"
	RETURN s
`

func BenchmarkForSort_None(b *testing.B) {
	RunBenchmarkNone(b, sortQuery)
}

func BenchmarkForSort_Basic(b *testing.B) {
	RunBenchmarkBasic(b, sortQuery)
}

func BenchmarkForSort_Full(b *testing.B) {
	RunBenchmarkFull(b, sortQuery)
}

func BenchmarkSortCollectMutableCapture_Full(b *testing.B) {
	RunBenchmarkFull(b, `
VAR value = 0
FUNC write(v) { value = v }
FUNC read() => value

RETURN FOR outer IN 1..4 {
  LET value = outer
  RETURN (FOR row IN 1..32 {
    write(row)
    SORT row DESC
    COLLECT WITH COUNT INTO count
    RETURN [count, value, read()]
  })
}`)
}
