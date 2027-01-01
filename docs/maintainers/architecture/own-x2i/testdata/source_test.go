package measure

import (
	"context"
	"io"

	r "github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	appCounts struct {
		Iterations, Nexts, Reads, Loans, Lengths                   int
		News, SourceReads, Appends, DestinationReads, EncodedLists int
		Requests, Starts, Opens, Peak, Live, Releases, Failures    int
	}
	stream struct {
		r.Value
		data []r.Value
		loan *scanCursor
	}
	measuredStream struct{ *stream }
	scanCursor     struct {
		data []r.Value
		i    int
	}
	eventList struct {
		*r.Array
		dst bool
	}
)

// The audit binary runs one operation at a time. All increments are compiled
// out of the timed binary. No mutable counter is shared across goroutines.
var physical appCounts

func (s *stream) Iterate(context.Context) (r.Iterator, error) {
	if audit {
		physical.Iterations++
	}

	if s.loan != nil {
		if audit {
			physical.Loans++
		}

		s.loan.i = 0

		return s.loan, nil
	}

	return &scanCursor{data: s.data}, nil
}

func (s measuredStream) Length(context.Context) (r.Int, error) {
	if audit {
		physical.Lengths++
	}

	return r.Int(len(s.data)), nil
}

func (s *scanCursor) Next(context.Context) (r.Value, r.Value, error) {
	if audit {
		physical.Nexts++
	}

	if s.i == len(s.data) {
		return r.None, r.None, io.EOF
	}

	if audit {
		physical.Reads++
	}

	i := s.i
	s.i++

	return s.data[i], r.Int(i), nil
}

func (l *eventList) New(ctx context.Context) (r.List, error) {
	if audit {
		physical.News++
	}

	n, err := l.Array.Length(ctx)
	if err != nil {
		return nil, err
	}

	return &eventList{Array: r.NewArray(int(n)), dst: true}, nil
}

func (l *eventList) Length(ctx context.Context) (r.Int, error) {
	if audit {
		if l.dst {
			physical.EncodedLists++
		} else {
			physical.Lengths++
		}
	}

	return l.Array.Length(ctx)
}

func (l *eventList) Append(ctx context.Context, v r.Value) error {
	if audit {
		if !l.dst {
			panic("mutated source")
		}

		physical.Appends++
	}

	return l.Array.Append(ctx, v)
}

func (l *eventList) At(ctx context.Context, i r.Int) (r.Value, error) {
	if audit {
		if l.dst {
			physical.DestinationReads++
		} else {
			physical.SourceReads++
		}
	}

	return l.Array.At(ctx, i)
}
