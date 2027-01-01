package cleanup

import (
	"errors"
	"testing"
)

func TestPreferredJoinFailure(t *testing.T) {
	primary := errors.New("work")
	b, a := errors.New("B"), errors.New("A")
	r := route{policy: join, report: func(err error) {
		t.Fatalf("reported a returned failure: %v", err)
	}}

	t.Run("zero", func(t *testing.T) {
		check(t, r.failure(nil, nil))
	})
	t.Run("primary-only", func(t *testing.T) {
		if got := r.failure(primary, nil); got != primary {
			t.Fatalf("sole primary changed: got %T, want the original error", got)
		}
	})
	t.Run("cleanup-only", func(t *testing.T) {
		if got := r.failure(nil, nil, b, nil); got != b {
			t.Fatalf("sole cleanup error changed: got %T, want the original error", got)
		}
	})
	t.Run("ordered-occurrences", func(t *testing.T) {
		assertOrder(t, r.failure(primary, b, nil, a, b), primary, b, a, b)
		check(t, r.close())
	})
}

func TestPreferredJoinClose(t *testing.T) {
	b, a := errors.New("B"), errors.New("A")
	prejoined := errors.Join(b, a)
	r := route{policy: join, report: func(err error) {
		t.Fatalf("reported a returned close error: %v", err)
	}}

	t.Run("zero", func(t *testing.T) {
		check(t, r.close())
		check(t, r.close(nil, nil))
	})
	t.Run("single", func(t *testing.T) {
		if got := r.close(nil, b, nil); got != b {
			t.Fatalf("sole disposal error changed: got %T, want the original error", got)
		}
	})
	t.Run("prejoined", func(t *testing.T) {
		if got := r.close(nil, prejoined); got != prejoined {
			t.Fatalf("sole prejoined error changed: got %T, want the original aggregate", got)
		}
	})
	t.Run("ordered-occurrences", func(t *testing.T) {
		assertOrder(t, r.close(b, nil, a, b), b, a, b)
		check(t, r.close())
	})
}

func TestPreferredJoinPropagatingPanic(t *testing.T) {
	primary := errors.New("work panic")
	b, a := errors.New("B"), errors.New("A")

	for _, drain := range []struct {
		name   string
		faults []error
		want   []error
	}{
		{name: "empty", faults: []error{nil, nil}},
		{name: "individual", faults: []error{b, nil, a}, want: []error{b, a}},
		{name: "prejoined", faults: []error{errors.Join(b, a)}, want: []error{b, a}},
	} {
		t.Run(drain.name, func(t *testing.T) {
			for _, sink := range []struct {
				name          string
				absent        bool
				reporterPanic bool
				fallbackPanic bool
			}{
				{name: "healthy"},
				{name: "absent", absent: true},
				{name: "panicking-reporter", reporterPanic: true},
				{name: "panicking-fallback", reporterPanic: true, fallbackPanic: true},
			} {
				t.Run(sink.name, func(t *testing.T) {
					var reports, fallbacks []error
					r := route{policy: join, fallback: func(err error) {
						fallbacks = append(fallbacks, err)
						if sink.fallbackPanic {
							panic("fallback")
						}
					}}
					if !sink.absent {
						r.report = func(err error) {
							reports = append(reports, err)
							if sink.reporterPanic {
								panic("reporter")
							}
						}
					}

					var caught any
					func() {
						defer func() { caught = recover() }()
						r.propagate(primary, drain.faults...)
					}()
					if caught != primary {
						t.Fatalf("caught %v, want the original panic", caught)
					}

					var wantReports, wantFallbacks int
					if len(drain.want) > 0 {
						if !sink.absent {
							wantReports = 1
						}

						if sink.absent || sink.reporterPanic {
							wantFallbacks = 1
						}
					}

					if len(reports) != wantReports || len(fallbacks) != wantFallbacks {
						t.Fatalf("attempts: reporter=%d fallback=%d, want reporter=%d fallback=%d",
							len(reports), len(fallbacks), wantReports, wantFallbacks)
					}

					if wantReports == 1 {
						assertOrder(t, reports[0], drain.want...)
					}

					if wantFallbacks == 1 {
						assertOrder(t, fallbacks[0], drain.want...)
						if wantReports == 1 && fallbacks[0] != reports[0] {
							t.Fatal("fallback received a different diagnostic")
						}
					}
				})
			}
		})
	}
}

func TestPreferredJoinDistinctOperations(t *testing.T) {
	repeated := errors.New("release")
	var reports []error
	r := route{policy: join, report: func(err error) {
		reports = append(reports, err)
	}}

	for i := 1; i <= 2; i++ {
		check(t, r.private(nil, repeated))
		if len(reports) != i || reports[i-1] != repeated {
			t.Fatalf("operation %d: got reports %v, want %d separate reports of the original error", i, reports, i)
		}
	}

	check(t, r.close())
	if len(reports) != 2 {
		t.Fatalf("close replayed a report: %v", reports)
	}
}
