package lab

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	backend      struct{ refs, starts, ends int }
	lengthSource struct {
		runtime.Value
		shared *backend
		lease  *view
		saved  context.Context
	}
	encoder struct {
		provider *provider
		crash    bool
	}
)

func (s *lengthSource) Length(ctx context.Context) (runtime.Int, error) {
	s.saved = ctx
	v, err := Acquire(ctx, func(context.Context) (*view, func() error, error) {
		b := s.shared
		if b.refs == 0 {
			b.starts++
		}

		b.refs++
		lease := &view{Value: runtime.Int(7)}

		return lease, func() error {
			b.refs--
			if b.refs == 0 {
				b.ends++
			}

			return lease.Close()
		}, nil
	})
	s.lease = v

	return 7, err
}

func (e encoder) Encode(ctx context.Context, w io.Writer, _ runtime.Value) error {
	if _, err := Acquire(ctx, e.provider.open); err != nil {
		return err
	}

	if _, err := io.WriteString(w, "prefix"); err != nil {
		return err
	}

	if e.crash {
		panic(errWork)
	}

	return errWork
}

func (encoder) EncodeWith() encoding.EncoderConfigurer { panic("unused configuration") }
