package vm

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	retryTrace struct {
		live   map[*retryCursor]bool
		events []string
		peak   int
	}

	retrySource struct {
		runtime.Value
		trace  *retryTrace
		opened []*retryCursor
	}

	retryCursor struct {
		trace *retryTrace
		id    string
		rows  []runtime.Int
		pos   int
	}
)

func (s *retrySource) Copy() runtime.Value { return s }

func (s *retrySource) Iterate(context.Context) (runtime.Iterator, error) {
	s.trace.events = append(s.trace.events, "Iterate("+s.String()+")")

	return nil, errors.New("bypassed cursor grant")
}

func (s *retrySource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	trace := s.trace
	trace.events = append(trace.events, "grant:"+s.String())

	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		n := len(s.opened) + 1
		rows := []runtime.Int{10, 20}
		if s.String() == "I" {
			// Distinguish a stale row from the new attempt's first row.
			rows = []runtime.Int{runtime.Int(100 + n)}
		}

		cursor := &retryCursor{trace: trace, id: fmt.Sprintf("%s%d", s.String(), n), rows: rows}
		s.opened = append(s.opened, cursor)
		trace.live[cursor] = true
		trace.peak = max(trace.peak, len(trace.live))
		trace.events = append(trace.events, "+"+cursor.id)

		return cursor, nil
	}), nil
}

func (c *retryCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if !c.trace.live[c] {
		c.trace.events = append(c.trace.events, "stale-read:"+c.id)

		return nil, nil, errors.New("read outside cursor lifetime")
	}

	if c.pos == len(c.rows) {
		c.trace.events = append(c.trace.events, c.id+":eof")

		return nil, nil, io.EOF
	}

	row := c.rows[c.pos]
	c.trace.events = append(c.trace.events, fmt.Sprintf("%s:%d", c.id, row))
	c.pos++

	return row, runtime.Int(c.pos - 1), nil
}

func (c *retryCursor) Close() error {
	if !c.trace.live[c] {
		c.trace.events = append(c.trace.events, "stale-close:"+c.id)

		return errors.New("close outside cursor lifetime")
	}

	c.trace.events = append(c.trace.events, "-"+c.id)
	delete(c.trace.live, c)

	return nil
}
