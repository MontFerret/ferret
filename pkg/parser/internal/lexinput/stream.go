package lexinput

import (
	"unicode"

	"github.com/antlr4-go/antlr/v4"
)

type upperStream struct {
	antlr.CharStream
}

// Upper folds lookahead while leaving source text and offsets intact.
func Upper(input antlr.CharStream) antlr.CharStream {
	return &upperStream{CharStream: input}
}

func (s *upperStream) LA(offset int) int {
	return Fold(s.CharStream.LA(offset), true)
}

// Fold leaves negative stream markers, including EOF, intact.
func Fold(value int, upper bool) int {
	if value < 0 {
		return value
	}

	if upper {
		return int(unicode.ToUpper(rune(value)))
	}

	return int(unicode.ToLower(rune(value)))
}
