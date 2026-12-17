package invocation

import (
	"errors"
	"testing"
)

func TestReportGuard(t *testing.T) {
	work, a, b := errors.New("work"), errors.New("a"), errors.New("b")
	diag := errors.Join(b, a)

	for _, mode := range []string{"absent", "installed", "panic", "both panic"} {
		t.Run(mode, func(t *testing.T) {
			var sink, fallback int
			r := Reporter{fallback: func(err error) {
				fallback++
				if err != diag {
					t.Errorf("fallback received %v", err)
				}
				if mode == "both panic" {
					panic("fallback")
				}
			}}
			if mode != "absent" {
				r.sink = func(err error) {
					sink++
					if err != diag {
						t.Errorf("sink received %v", err)
					}
					if mode != "installed" {
						panic("sink")
					}
				}
			}

			r.Notify(nil)
			var caught any
			func() {
				defer func() { caught = recover() }()
				defer r.Notify(diag)
				panic(work)
			}()

			wantSink, wantFallback := 1, 1
			if mode == "absent" {
				wantSink = 0
			}
			if mode == "installed" {
				wantFallback = 0
			}
			if sink != wantSink || fallback != wantFallback || caught != work {
				t.Fatalf("sink=%d fallback=%d original=%t", sink, fallback, caught == work)
			}
		})
	}
}
