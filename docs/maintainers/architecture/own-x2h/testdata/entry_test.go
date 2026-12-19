package lifetime

import (
	"context"
	"slices"
	"testing"
	"time"
)

type (
	entryMarker  struct{}
	entryWrapper struct {
		context.Context
		calls []string
	}
)

func TestWrappedEntry(t *testing.T) {
	root := Begin(t.Context(), Policy{Limit: 2})
	defer root.End()

	var enclosing Boundary
	if !enclosing.Enter(root, nil, false) {
		t.Fatal("missing enclosing scope")
	}
	defer enclosing.End()

	for _, tc := range []struct {
		name    string
		ctx     context.Context
		managed bool
	}{
		{"missing", context.Background(), false},
		{"root", root, true},
		{"scope", &enclosing, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := context.WithValue(tc.ctx, entryMarker{}, 73)
			ctx := &entryWrapper{Context: parent}
			var child Boundary
			if got := child.Enter(ctx, &enclosing, false); got != tc.managed || child.Entered() != got {
				t.Fatalf("accepted %t, entered %t", got, child.Entered())
			}
			if !slices.Equal(ctx.calls, []string{"authority"}) {
				t.Fatal(ctx.calls)
			}
			if tc.managed {
				if child.up != &enclosing || child.r != root || child.parent != ctx {
					t.Fatal("lost structural or forwarding parent")
				}
				checkForwarding(t, &child, ctx)
			}
			if err := child.End(); err != nil {
				t.Fatal(err)
			}

			ctx.calls = nil
			forwarded, opened := Open(ctx, true)
			if (opened != nil) != tc.managed || !slices.Equal(ctx.calls, []string{"authority"}) {
				t.Fatalf("opened %t, calls %v", opened != nil, ctx.calls)
			}
			if opened == nil {
				if forwarded != ctx {
					t.Fatal("changed unmanaged context")
				}

				return
			}
			if forwarded != opened || !opened.build || opened.parent != ctx {
				t.Fatal("wrong destination or parent")
			}
			checkForwarding(t, forwarded, ctx)
			if err := opened.End(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func (w *entryWrapper) Value(k any) any {
	label := "value"
	if _, ok := k.(key); ok {
		label = "authority"
	}
	w.calls = append(w.calls, label)

	return w.Context.Value(k)
}

func (w *entryWrapper) Deadline() (time.Time, bool) {
	w.calls = append(w.calls, "deadline")

	return w.Context.Deadline()
}

func (w *entryWrapper) Done() <-chan struct{} {
	w.calls = append(w.calls, "done")

	return w.Context.Done()
}

func (w *entryWrapper) Err() error {
	w.calls = append(w.calls, "err")

	return w.Context.Err()
}

func checkForwarding(t *testing.T, c context.Context, w *entryWrapper) {
	t.Helper()
	d, ok := c.Deadline()
	want, present := w.Context.Deadline()
	if d != want || ok != present || c.Done() != w.Context.Done() || c.Err() != w.Context.Err() || c.Value(entryMarker{}) != 73 {
		t.Fatal("lost forwarding behavior")
	}
	if !slices.Equal(w.calls, []string{"authority", "deadline", "done", "err", "value"}) {
		t.Fatal(w.calls)
	}
}
