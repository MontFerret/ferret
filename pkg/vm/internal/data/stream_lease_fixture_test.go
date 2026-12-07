package data

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type failingStream struct {
	err    error
	closes int
}

func (s *failingStream) Read(context.Context) <-chan runtime.Message {
	messages := make(chan runtime.Message)
	close(messages)

	return messages
}

func (s *failingStream) Close() error {
	s.closes++

	return s.err
}
