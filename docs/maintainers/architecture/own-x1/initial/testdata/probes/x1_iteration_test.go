package ferret_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/file"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestX1Loop(t *testing.T) {
	fail := errors.New("cursor failed")
	for _, tc := range []struct {
		name, limit         string
		nextErr, closeErr   error
		calls, closes, rows int
	}{
		{"complete", "", nil, nil, 4, 1, 3},
		{"limit", "LIMIT 1", nil, nil, 2, 1, 1},
		{"next_error", "", fail, nil, 2, 0, 0},
		{"close_error", "", nil, fail, 4, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s := &x1Source{cursor: x1Cursor{nextErr: tc.nextErr, closeErr: tc.closeErr}}
			src := file.NewAnonymousSource("FOR x IN @src " + tc.limit + " RETURN x")
			r, err := x1Engine(t).Run(ctx, src, ferret.WithSessionParam("src", s))
			if tc.rows == 0 {
				if r != nil || !errors.Is(err, fail) {
					t.Fatalf("result %T, error %v", r, err)
				}
			} else {
				x1Check(t, err)

				for i := 1; i <= tc.rows; i++ {
					x1Next(t, r, runtime.Int(i))
				}

				if _, err := r.Next(ctx); !errors.Is(err, io.EOF) {
					t.Fatalf("expected EOF, got %v", err)
				}

				x1Check(t, r.Close())
			}

			x1SourceCounts(t, s, 1, tc.calls, tc.closes, 0)
		})
	}
}

func TestX1Rows(t *testing.T) {
	fail := errors.New("row failed")
	for _, tc := range []struct {
		name         string
		rows         int
		endErr       error
		opens, calls int
	}{
		{"unread", 0, nil, 0, 0},
		{"partial", 1, nil, 1, 1},
		{"complete", 3, io.EOF, 1, 4},
		{"next_error", 1, fail, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s := &x1Source{}
			if tc.endErr == fail {
				s.cursor.nextErr = fail
			}

			r, err := x1Engine(t).Run(ctx, file.NewAnonymousSource("RETURN @src"), ferret.WithSessionParam("src", s))
			x1Check(t, err)

			if ferret.IsScalar(r) || s.opens != 0 {
				t.Fatalf("result %T, opens %d", r, s.opens)
			}

			for i := 1; i <= tc.rows; i++ {
				x1Next(t, r, runtime.Int(i))
			}

			if tc.endErr != nil {
				for i := 0; i < 2; i++ {
					if _, err := r.Next(ctx); !errors.Is(err, tc.endErr) {
						t.Fatalf("read %d after final row returned %v", i+1, err)
					}
				}
			}

			if s.closes != 0 {
				t.Fatalf("premature source closes %d", s.closes)
			}

			x1Check(t, r.Close())
			x1SourceCounts(t, s, tc.opens, tc.calls, 0, 1)
		})
	}
}

func TestX1WaitFor(t *testing.T) {
	fail := errors.New("message failed")
	for _, tc := range []struct {
		name    string
		message runtime.Message
		wantErr error
		closes  int
	}{
		{"event", runtime.NewValueMessage(runtime.Int(7)), nil, 1},
		{"channel_eof", nil, nil, 0},
		{"message_error", runtime.NewErrorMessage(fail), fail, 0},
		{"canceled_silent", nil, runtime.ErrTimeout, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			o := &x1Observable{}
			s := &o.stream
			s.messages = make(chan runtime.Message, 1)
			timeout := "1000"
			switch {
			case tc.message != nil:
				s.messages <- tc.message
			case tc.wantErr == runtime.ErrTimeout:
				s.cancel = cancel
				timeout = "20"
			default:
				close(s.messages)
			}

			src := file.NewAnonymousSource(`LET obs = @obs WAITFOR EVENT "test" IN obs TIMEOUT ` + timeout + " RETURN 1")
			r, err := x1Engine(t).Run(ctx, src, ferret.WithSessionParam("obs", o))
			if !errors.Is(err, tc.wantErr) || (r == nil) != (err != nil) {
				t.Fatalf("result %T, error %v, want %v", r, err, tc.wantErr)
			}

			if r != nil {
				x1Next(t, r, runtime.Int(1))
				x1Check(t, r.Close())
			}

			if s.cancel != nil && s.readErr != context.Canceled {
				t.Fatalf("Read did not observe cancellation, got %v", s.readErr)
			}

			t.Logf("subscriptions %d, reads %d, Read cancellation %v, run cause matches %v, stream closes %d, observable closes %d",
				o.subscriptions, s.reads, s.readErr, tc.wantErr, s.closes, o.closes)
			if o.subscriptions != 1 || s.reads != 1 || s.closes != tc.closes || o.closes != 0 {
				t.Fatal("unexpected subscription or close counts")
			}
		})
	}
}

func x1SourceCounts(t *testing.T, s *x1Source, opens, calls, cursorCloses, sourceCloses int) {
	t.Helper()
	t.Logf("opens %d, Next %d, cursor closes %d, source closes %d", s.opens, s.cursor.calls, s.cursor.closes, s.closes)
	if s.opens != opens || s.cursor.calls != calls || s.cursor.closes != cursorCloses || s.closes != sourceCloses {
		t.Fatalf("want %d / %d / %d / %d", opens, calls, cursorCloses, sourceCloses)
	}
}
