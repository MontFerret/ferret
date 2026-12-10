package main

import (
	"fmt"
	"strings"
)

func replaceOnce(source, old, replacement string) (string, error) {
	if strings.Count(source, old) != 1 {
		return "", fmt.Errorf("expected exactly one overlay anchor %q", old)
	}
	return strings.Replace(source, old, replacement, 1), nil
}

func twoWord(source string) (string, error) {
	var err error
	for _, change := range [][2]string{
		{"\t\topen   hostDescriptor\n\t\tclosed hostDescriptor\n\t\tfirst  [1]hostAttempt\n", ""},
		{"descriptor atomic.Pointer[hostDescriptor]", "host *hostCallContext\n\t\tstate atomic.Pointer[cleanup.Scope]"},
		{"\towned.open.host = (*hostCallContext)(owned)\n\towned.closed = hostDescriptor{host: (*hostCallContext)(owned), scope: &finishedHostAttempt}\n", ""},
		{"\tr.slots = owned.first[:]\n", ""},
	} {
		source, err = replaceOnce(source, change[0], change[1])
		if err != nil {
			return "", err
		}
	}
	start := strings.Index(source, "func (r *cleanupRoute) nextHostAttempt()")
	end := strings.Index(source, "func (c *routedContext) Deadline()")
	if start < 0 || end <= start {
		return "", fmt.Errorf("missing two-word method boundaries")
	}
	methods := `func (r *cleanupRoute) nextHostAttempt() *hostAttempt {
	return &hostAttempt{host: (*hostCallContext)(r.owned)}
}

var finishedHostAttempt cleanup.Scope

func (a *hostAttempt) Deadline() (time.Time, bool) { return a.host.Deadline() }
func (a *hostAttempt) Done() <-chan struct{} { return a.host.Done() }
func (a *hostAttempt) Err() error { return a.host.Err() }
func (a *hostAttempt) AfterFunc(f func()) func() bool { return a.host.AfterFunc(f) }
func (*hostAttempt) Adopt(runtime.ManagedResource) error { return runtime.ErrOwnershipUnavailable }

func (a *hostAttempt) Value(key any) any {
	if !cleanup.IsScopeKey(key) { return a.host.Value(key) }
	state := a.state.Load()
	for {
		if state != nil && state != &finishedHostAttempt { return state }
		private := cleanup.NewScope(a.host.scope.Reporter())
		if state == &finishedHostAttempt { private.Seal() }
		if a.state.CompareAndSwap(state, private) { return private }
		state = a.state.Load()
	}
}

func (a *hostAttempt) finish() error {
	state := a.state.Load()
	if state == nil {
		if a.state.CompareAndSwap(nil, &finishedHostAttempt) { return nil }
		state = a.state.Load()
	}
	if state == &finishedHostAttempt { return nil }
	return state.Seal()
}

`
	return source[:start] + methods + source[end:], nil
}
