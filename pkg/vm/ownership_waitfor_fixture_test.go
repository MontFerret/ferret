package vm_test

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	waitBenchSource struct {
		runtime.Value
		message  runtime.Message
		loan     waitBenchStream
		starts   int
		releases int
		loans    int
	}

	waitBenchLoan struct{ *waitBenchSource }

	waitBenchStream struct {
		source *waitBenchSource
		queue  chan runtime.Message
	}
)

func newWaitBenchSource(value runtime.Int) *waitBenchSource {
	s := &waitBenchSource{Value: value}
	if value != 0 {
		s.message = runtime.NewValueMessage(value)
	}

	s.loan = waitBenchStream{source: s, queue: make(chan runtime.Message, 1)}

	return s
}

func (s *waitBenchSource) Copy() runtime.Value { return s }

func (s *waitBenchSource) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	s.starts++
	stream := &waitBenchStream{source: s, queue: make(chan runtime.Message, 1)}
	if s.message != nil {
		stream.queue <- s.message
	}

	return stream, nil
}

func (s *waitBenchLoan) Copy() runtime.Value { return s }

func (s *waitBenchLoan) StreamGrant(context.Context, runtime.Subscription) (runtime.StreamGrant, error) {
	s.loans++
	if s.message != nil {
		s.loan.queue <- s.message
	}

	return runtime.BorrowedStream(&s.loan), nil
}

func (s *waitBenchStream) Read(context.Context) <-chan runtime.Message { return s.queue }

func (s *waitBenchStream) Close() error {
	s.source.releases++

	return nil
}

func (s *waitBenchSource) input(loan bool) runtime.Value {
	if loan {
		return &waitBenchLoan{s}
	}

	return s
}
