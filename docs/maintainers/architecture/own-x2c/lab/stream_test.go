package lab

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestSubscription(t *testing.T) {
	for _, mode := range []string{"ok", "prefix", "late"} {
		partial := mode != "ok"
		ready := make(chan struct{})
		left, right := make(chan struct{}), make(chan struct{})
		arms := []runtime.Observable{
			&observable{source: new(stream), started: left, other: right, late: mode == "late"},
			&observable{source: new(stream), started: right, other: left, fault: partial},
			&observable{source: new(stream), borrowed: true},
		}
		if mode == "prefix" {
			arms[1].(*observable).other = ready
		}

		out, err := Run(t.Context(), 2, nil, func(run context.Context) error {
			err := WithScope(run, func(op context.Context) error {
				group, cancel := context.WithCancel(op)
				defer cancel()
				var wg sync.WaitGroup
				errs := make([]error, len(arms))
				for i, o := range arms {
					wg.Go(func() {
						s, err := o.Subscribe(group, runtime.Subscription{})
						if err != nil {
							errs[i] = err
							cancel()

							return
						}

						if i == 0 {
							close(ready)
						}

						if (<-s.Read(group)).Value() != runtime.Int(7) {
							t.Error("wrong event")
						}
					})
				}

				wg.Wait()
				if partial {
					if mode == "late" {
						expect(t, errs[0], context.Canceled)
					} else {
						must(t, errs[0])
					}

					expect(t, errs[1], errWork)
				}

				return errors.Join(errs...)
			})
			if partial {
				expect(t, err, errWork)
			} else {
				must(t, err)
			}

			for i, o := range arms {
				want := int32(1)
				if i == 2 || i == 1 && partial {
					want = 0
				}

				if got := o.(*observable).source.closes.Load(); got != want {
					t.Fatal(i, got, want)
				}
			}

			return nil
		})
		must(t, err)
		must(t, out.Close())
	}
}
