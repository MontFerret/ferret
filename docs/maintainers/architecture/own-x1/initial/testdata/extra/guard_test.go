package ferret_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/file"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// A cooperative provider can cover a single eager traversal without
// intercepting any register writes. The scope ends only after consumption.
type guardSource struct {
	x1Source
	attempted bool
}

func (s *guardSource) Copy() runtime.Value { return s }

func (s *guardSource) Iterate(context.Context) (runtime.Iterator, error) {
	s.opens++

	return s, nil
}

func (s *guardSource) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	return s.cursor.Next(ctx)
}

func (s *guardSource) Close() error {
	if s.opens == 0 || s.attempted {
		return nil
	}

	s.attempted = true

	return s.cursor.Close()
}

func (s *guardSource) run(e *ferret.Engine, query string, failure error) (err error) {
	defer func() { err = errors.Join(err, s.Close()) }()

	r, err := e.Run(context.Background(), file.NewAnonymousSource(query), ferret.WithSessionParam("src", s),
		vm.WithFunction("FAILX", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			return nil, failure
		}))
	if err != nil {
		return err
	}

	return r.Close()
}

func TestGuarded(t *testing.T) {
	for _, tc := range []struct {
		name, query         string
		failNext, failClose bool
	}{
		{"eof", "FOR i IN @src RETURN i", false, false},
		{"partial", "FOR i IN @src LIMIT 1 RETURN i", false, false},
		{"caught", "LET r = (FOR i IN @src LIMIT 1 RETURN FAILX())? RETURN r", false, false},
		{"combined", "FOR i IN @src RETURN i", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &guardSource{}
			failure := errors.New("stage")
			closeErr := errors.New("release")
			if tc.failNext {
				s.cursor.nextErr = failure
			}
			if tc.failClose {
				s.cursor.closeErr = closeErr
			}

			err := s.run(x1Engine(t), tc.query, failure)
			t.Logf("opens=%d closes=%d err=%v", s.opens, s.cursor.closes, err)
			if s.opens != 1 || s.cursor.closes != 1 || errors.Is(err, failure) != tc.failNext || errors.Is(err, closeErr) != tc.failClose || (!tc.failNext && !tc.failClose && err != nil) {
				t.Fatal("wrong outcome")
			}
		})
	}
}
