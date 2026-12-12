package ownx1_test

import (
	"errors"
	"io"

	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	source struct {
		issued, open, peak, attempts, limit int
	}
	lease struct {
		fr.Int
		src                *source
		closed, registered bool
	}
	batch struct {
		pending []io.Closer
		closed  bool
	}
	batchKey  struct{}
	closeFunc func() error
)

var errUnavailable = errors.New("resource unavailable")

func (s *source) acquire() (*lease, error) {
	if s.limit != 0 && s.open >= s.limit {
		return nil, errUnavailable
	}

	s.issued++
	s.open++
	s.peak = max(s.open, s.peak)

	return &lease{Int: fr.Int(s.issued), src: s}, nil
}

func (l *lease) Copy() fr.Value { return l }

func (l *lease) Close() error {
	l.src.attempts++

	if l.closed {
		return errUnavailable
	}

	l.closed = true
	l.src.open--

	return nil
}

func (b *batch) add(l *lease) error {
	if b.closed || l.registered || l.closed {
		return errUnavailable
	}

	b.pending = append(b.pending, l)
	l.registered = true

	return nil
}

func (b *batch) attempt(c io.Closer) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("close panicked")
		}
	}()

	return c.Close()
}

func (b *batch) Close() error {
	if b.closed {
		return nil
	}

	b.closed = true
	var err error

	for i := len(b.pending) - 1; i >= 0; i-- {
		if e := b.attempt(b.pending[i]); e != nil {
			err = errors.Join(err, e)
		}
	}

	b.pending = nil

	return err
}

func (f closeFunc) Close() error { return f() }
