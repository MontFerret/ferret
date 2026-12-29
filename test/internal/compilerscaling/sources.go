// Package compilerscaling builds the COMP.1 sources shared by compiler tests
// and the monitored warm benchmarks. All counts are positive.
package compilerscaling

import "strings"

// LiteralAddition returns a left-associative chain of n ones.
func LiteralAddition(n int) string {
	return "RETURN " + Join(n, "1", " + ")
}

// SumArguments calls the SUM fixture with n literal ones.
func SumArguments(n int) string {
	return "RETURN SUM(" + Join(n, "1", ", ") + ")"
}

// Join separates n copies of item with sep.
func Join(n int, item, sep string) string {
	return strings.Repeat(item+sep, n-1) + item
}
