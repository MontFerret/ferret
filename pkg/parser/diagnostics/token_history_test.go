package diagnostics

import (
	"reflect"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

func TestTokenHistoryIterate(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		want     []string
		capacity int
	}{
		{name: "empty", capacity: 3},
		{name: "zero capacity", input: "one", capacity: 0},
		{name: "single", input: "one", capacity: 3, want: []string{"one"}},
		{name: "multiple", input: "one two three", capacity: 3, want: []string{"one", "two", "three"}},
		{name: "at capacity", input: "one two", capacity: 2, want: []string{"one", "two"}},
		{name: "evicted oldest", input: "one two three", capacity: 2, want: []string{"two", "three"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			history := NewTokenHistory(test.capacity)
			for _, token := range lexDefaultTokens(test.input) {
				history.Add(token)
			}

			var got []string
			history.Iterate(func(token antlr.Token) bool {
				got = append(got, token.GetText())
				return true
			})

			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("Iterate() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestTokenHistoryIterateDuplicateHandling(t *testing.T) {
	tokens := lexDefaultTokens("one two")
	history := NewTokenHistory(3)
	history.Add(tokens[0])
	history.Add(tokens[0])
	history.Add(tokens[1])
	history.Add(tokens[0])

	var got []string
	history.Iterate(func(token antlr.Token) bool {
		got = append(got, token.GetText())
		return true
	})

	want := []string{"one", "two", "one"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Iterate() = %v, want %v", got, want)
	}
}

func TestTokenHistoryIterateStopsWhenYieldReturnsFalse(t *testing.T) {
	history := NewTokenHistory(3)
	for _, token := range lexDefaultTokens("one two three") {
		history.Add(token)
	}

	var got []string
	history.Iterate(func(token antlr.Token) bool {
		got = append(got, token.GetText())
		return false
	})

	want := []string{"one"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Iterate() = %v, want %v", got, want)
	}
}
