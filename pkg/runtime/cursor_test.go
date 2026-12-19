package runtime_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

var visitAll = func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return true, nil }

// traversals exercises every runtime consumer of a cursor grant.
func traversals(list func(*grantSource) runtime.List) map[string]func(ctx context.Context, src *grantSource) error {
	return map[string]func(ctx context.Context, src *grantSource) error{
		"ForEach": func(ctx context.Context, src *grantSource) error { return runtime.ForEach(ctx, src, visitAll) },
		"ToList":  func(ctx context.Context, src *grantSource) error { _, err := runtime.ToList(ctx, src); return err },
		"ToMap":   func(ctx context.Context, src *grantSource) error { _, err := runtime.ToMap(ctx, src); return err },
		"ToInt":   func(ctx context.Context, src *grantSource) error { _, err := runtime.ToInt(ctx, list(src)); return err },
		"ToFloat": func(ctx context.Context, src *grantSource) error {
			_, err := runtime.ToFloat(ctx, list(src))
			return err
		},
		"OpenCursor": func(ctx context.Context, src *grantSource) (err error) {
			cursor, err := runtime.OpenCursor(ctx, src)
			if err != nil {
				return err
			}
			defer func() {
				if closeErr := cursor.Close(); closeErr != nil {
					err = errors.Join(err, closeErr)
				}
			}()

			return runtime.ForEachIter(ctx, cursor.Iterator(), visitAll)
		},
	}
}

func asList(src *grantSource) runtime.List {
	return &grantList{Array: runtime.NewArray(0), source: src}
}

func TestBorrowedCursorGrantsAreLoans(t *testing.T) {
	for name, traverse := range traversals(asList) {
		for _, shape := range []string{"self", "distinct"} {
			t.Run(name+"/"+shape, func(t *testing.T) {
				cursor := &countingCursor{values: ints(1, 2)}
				var src *grantSource
				if shape == "self" {
					// The producer lends itself: the grant names the same object.
					src = &grantSource{}
					self := &selfCursor{grantSource: src, countingCursor: cursor}
					src.grant = func(context.Context) (runtime.CursorGrant, error) { return runtime.BorrowedCursor(self), nil }
				} else {
					src = borrowedSource(cursor)
				}

				if err := traverse(t.Context(), src); err != nil {
					t.Fatal(err)
				}

				if cursor.closes != 0 || cursor.reads != 3 || src.grants != 1 {
					t.Fatalf("closes=%d reads=%d grants=%d; a loan is never released", cursor.closes, cursor.reads, src.grants)
				}

				if _, _, err := cursor.Next(t.Context()); !errors.Is(err, io.EOF) {
					t.Fatalf("lent cursor unusable after traversal: %v", err)
				}
			})
		}
	}
}

// An undeclared producer's iterator is a loan to OpenCursor, while ForEach
// keeps the alpha close-if-closer rule for it until the 2.7e activation.
func TestUndeclaredIteratorIsLoanToOpenCursor(t *testing.T) {
	cursor := &countingCursor{values: ints(1)}
	src := &traversalSource{iter: cursor}
	opened, err := runtime.OpenCursor(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}

	if err := runtime.ForEachIter(t.Context(), opened.Iterator(), visitAll); err != nil {
		t.Fatal(err)
	}

	if err := opened.Close(); err != nil || cursor.closes != 0 {
		t.Fatalf("loan released: closes=%d err=%v", cursor.closes, err)
	}

	if err := opened.Publish(); err != nil {
		t.Fatalf("publishing a loan = %v", err)
	}

	if err := runtime.ForEach(t.Context(), src, visitAll); err != nil || cursor.closes != 1 {
		t.Fatalf("legacy ForEach closes=%d err=%v", cursor.closes, err)
	}
}

// A forwarder is declared only when its wrapped source is. Around an undeclared
// source it is undeclared too: its grant is never resolved, OpenCursor lends
// the Iterate result and ForEach keeps the alpha close-if-closer rule, exactly
// as for the unwrapped source.
func TestCursorProviderOfHonorsForwarders(t *testing.T) {
	t.Run("plain provider and plain iterable", func(t *testing.T) {
		if _, declared := runtime.CursorProviderOf(borrowedSource(&countingCursor{})); !declared {
			t.Fatal("a CursorProvider is not declared")
		}

		if _, declared := runtime.CursorProviderOf(&traversalSource{iter: &countingCursor{}}); declared {
			t.Fatal("a plain Iterable is declared")
		}
	})

	for name, wrap := range map[string]func(runtime.Iterable) *forwardingSource{
		"direct": func(target runtime.Iterable) *forwardingSource { return &forwardingSource{target: target} },
		"nested": func(target runtime.Iterable) *forwardingSource {
			return &forwardingSource{target: &forwardingSource{target: target}}
		},
	} {
		t.Run(name+"/undeclared target", func(t *testing.T) {
			cursor := &countingCursor{values: ints(1, 2)}
			forwarder := wrap(&traversalSource{iter: cursor})
			if _, declared := runtime.CursorProviderOf(forwarder); declared {
				t.Fatal("forwarder of an undeclared target is declared")
			}

			opened, err := runtime.OpenCursor(t.Context(), forwarder)
			if err != nil {
				t.Fatal(err)
			}

			if err := runtime.ForEachIter(t.Context(), opened.Iterator(), visitAll); err != nil {
				t.Fatal(err)
			}

			if err := opened.Close(); err != nil || cursor.closes != 0 {
				t.Fatalf("OpenCursor released the loan: closes=%d err=%v", cursor.closes, err)
			}

			if err := runtime.ForEach(t.Context(), forwarder, visitAll); err != nil || cursor.closes != 1 {
				t.Fatalf("legacy ForEach closes=%d err=%v, want the alpha single release", cursor.closes, err)
			}

			if forwarder.grants != 0 {
				t.Fatalf("grants=%d; an undeclared forwarder's grant must not be resolved", forwarder.grants)
			}
		})

		t.Run(name+"/borrowed target", func(t *testing.T) {
			cursor := &countingCursor{values: ints(1, 2)}
			forwarder := wrap(borrowedSource(cursor))
			if err := runtime.ForEach(t.Context(), forwarder, visitAll); err != nil {
				t.Fatal(err)
			}

			if cursor.closes != 0 || cursor.reads != 3 || forwarder.grants != 1 {
				t.Fatalf("closes=%d reads=%d grants=%d; the forwarded loan is never released", cursor.closes, cursor.reads, forwarder.grants)
			}
		})

		t.Run(name+"/fresh target", func(t *testing.T) {
			target := freshSource(func() *countingCursor { return &countingCursor{values: ints(1, 2)} })
			if err := runtime.ForEach(t.Context(), wrap(target), visitAll); err != nil {
				t.Fatal(err)
			}

			if target.opens != 1 || target.last.closes != 1 || target.live != 0 {
				t.Fatalf("opens=%d closes=%d live=%d; the forwarded fresh cursor settles once", target.opens, target.last.closes, target.live)
			}
		})
	}
}

func TestFreshCursorStandaloneSettlesOnEveryExit(t *testing.T) {
	fault, cleanup := errors.New("read failed"), errors.New("release failed")
	payload := errors.New("read panicked")
	for name, traverse := range traversals(asList) {
		for _, tc := range []struct {
			wantPayload any
			cursor      func() *countingCursor
			name        string
			wantErr     []error
			persistent  bool
		}{
			{name: "exhaustion", cursor: func() *countingCursor { return &countingCursor{values: ints(1, 2)} }, wantErr: nil, wantPayload: nil, persistent: false},
			{name: "read error", cursor: func() *countingCursor { return &countingCursor{values: ints(1), nextErr: fault} }, wantErr: []error{fault}, wantPayload: nil, persistent: true},
			{name: "read and release errors", cursor: func() *countingCursor { return &countingCursor{nextErr: fault, closeErr: cleanup} }, wantErr: []error{fault, cleanup}, wantPayload: nil, persistent: true},
			{name: "release error", cursor: func() *countingCursor { return &countingCursor{closeErr: cleanup} }, wantErr: []error{cleanup}, wantPayload: nil, persistent: false},
			{name: "panicking read", cursor: func() *countingCursor { return &countingCursor{values: ints(1), readPanic: payload} }, wantErr: nil, wantPayload: payload, persistent: false},
			{name: "joined exhaustion", cursor: func() *countingCursor { return &countingCursor{nextErr: errors.Join(io.EOF, fault)} }, wantErr: []error{fault, io.EOF}, wantPayload: nil, persistent: false},
			{name: "wrapped exhaustion", cursor: func() *countingCursor { return &countingCursor{nextErr: fmt.Errorf("done: %w", io.EOF)} }, wantErr: nil, wantPayload: nil, persistent: false},
		} {
			if tc.persistent && (name == "ToInt" || name == "ToFloat") {
				// The numeric conversions skip non-terminal read errors and
				// retry the cursor. That alpha behavior is outside this task.
				continue
			}

			t.Run(name+"/"+tc.name, func(t *testing.T) {
				src := freshSource(tc.cursor)
				var err error
				recovered := func() (recovered any) {
					defer func() { recovered = recover() }()
					err = traverse(t.Context(), src)

					return nil
				}()
				if recovered != tc.wantPayload {
					t.Fatalf("panic = %v, want %v", recovered, tc.wantPayload)
				}

				for _, want := range tc.wantErr {
					if !errors.Is(err, want) {
						t.Fatalf("error %v lost %v", err, want)
					}
				}

				if len(tc.wantErr) == 0 && err != nil {
					t.Fatal(err)
				}

				if src.opens != 1 || src.last.closes != 1 || src.live != 0 {
					t.Fatalf("opens=%d closes=%d live=%d; want one open and one release", src.opens, src.last.closes, src.live)
				}
			})
		}
	}
}

func TestFreshCursorStandaloneEarlyExitAndCallbackFailure(t *testing.T) {
	fault := errors.New("callback failed")
	for _, tc := range []struct {
		wantErr   error
		predicate runtime.Predicate
		name      string
		wantReads int
	}{
		{name: "early break", predicate: func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return false, nil }, wantErr: nil, wantReads: 1},
		{name: "callback failure", predicate: func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return false, fault }, wantErr: fault, wantReads: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := freshSource(func() *countingCursor { return &countingCursor{values: ints(1, 2, 3)} })
			if err := runtime.ForEach(t.Context(), src, tc.predicate); !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}

			if src.last.closes != 1 || src.last.reads != tc.wantReads {
				t.Fatalf("closes=%d reads=%d", src.last.closes, src.last.reads)
			}
		})
	}
}

func TestFreshCursorCleanupPanicBecomesError(t *testing.T) {
	payload := errors.New("release panicked")
	src := freshSource(func() *countingCursor { return &countingCursor{closePanic: payload} })
	err := runtime.ForEach(t.Context(), src, visitAll)
	var fault *runtime.CleanupPanic
	if !errors.As(err, &fault) || fault.Payload != payload || !errors.Is(err, payload) {
		t.Fatalf("cleanup panic = %v", err)
	}

	if src.last.closes != 1 {
		t.Fatalf("closes = %d", src.last.closes)
	}
}

func TestFreshCursorRejectsBeforeTheFactoryRuns(t *testing.T) {
	grantErr := errors.New("grant failed")
	factoryErr := errors.New("factory failed")
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		ctx       context.Context
		source    runtime.Iterable
		want      error
		name      string
		wantOpens int
	}{
		{name: "cancelled", ctx: cancelled, source: freshSource(func() *countingCursor { return &countingCursor{} }), want: context.Canceled},
		{name: "zero grant", ctx: t.Context(), source: &grantSource{grant: func(context.Context) (runtime.CursorGrant, error) { return runtime.CursorGrant{}, nil }}, want: runtime.ErrInvalidAcquisition},
		{name: "grant error", ctx: t.Context(), source: &grantSource{grant: func(context.Context) (runtime.CursorGrant, error) { return runtime.CursorGrant{}, grantErr }}, want: grantErr},
		{name: "factory error", ctx: t.Context(), source: &grantSource{grant: func(context.Context) (runtime.CursorGrant, error) {
			return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) { return nil, factoryErr }), nil
		}}, want: factoryErr},
		{name: "nil source", ctx: t.Context(), source: nil, want: runtime.ErrInvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runtime.OpenCursor(tc.ctx, tc.source)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}

			if src, ok := tc.source.(*grantSource); ok && src.opens != 0 {
				t.Fatalf("factory ran %d times", src.opens)
			}
		})
	}
}

// A factory that hands out something it does not own, or nothing releasable,
// is a producer error. The traversal rejects it without touching the owner's
// resource and refunds its reservation.
func TestFreshCursorRejectsMalformedFactoryOutput(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	foreign := newManagedCursor(&countingCursor{})
	if err := owner.Permit().Adopt(foreign); err != nil {
		t.Fatal(err)
	}
	settled := newManagedCursor(&countingCursor{})
	if err := settled.Close(); err != nil || settled.closes != 1 {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		cursor runtime.Iterator
		want   error
		name   string
	}{
		{name: "foreign handle", cursor: foreign, want: runtime.ErrAcquisitionOwned},
		{name: "settled handle", cursor: settled, want: runtime.ErrAcquisitionSettled},
		{name: "no release action", cursor: plainCursor{cursor: &countingCursor{}}, want: runtime.ErrInvalidAcquisition},
		{name: "nil cursor", cursor: nil, want: runtime.ErrInvalidAcquisition},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := &grantSource{grant: func(context.Context) (runtime.CursorGrant, error) {
				return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) { return tc.cursor, nil }), nil
			}}
			if _, err := runtime.OpenCursor(t.Context(), src); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}

	if foreign.closes != 0 || settled.closes != 1 {
		t.Fatalf("rejection released foreign=%d settled=%d", foreign.closes, settled.closes)
	}

	if err := owner.Drain(); err != nil || foreign.closes != 1 {
		t.Fatalf("owner drain = %v, foreign closes = %d", err, foreign.closes)
	}
}

func TestFreshCursorStandaloneCannotPublish(t *testing.T) {
	src := freshSource(func() *countingCursor { return &countingCursor{} })
	cursor, err := runtime.OpenCursor(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}

	if err := cursor.Publish(); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatalf("standalone publish = %v", err)
	}

	if err := cursor.Close(); err != nil || src.last.closes != 1 {
		t.Fatalf("close = %v, closes = %d", err, src.last.closes)
	}

	if err := cursor.Close(); err != nil || src.last.closes != 1 {
		t.Fatalf("repeated close = %v, closes = %d", err, src.last.closes)
	}

	if err := cursor.Publish(); !errors.Is(err, runtime.ErrAcquisitionSettled) {
		t.Fatalf("publish after close = %v", err)
	}
}

func TestFreshCursorUnderIssuedAuthority(t *testing.T) {
	ctx := t.Context()
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	fresh := func() *grantSource {
		return freshSource(func() *countingCursor { return &countingCursor{values: ints(1)} })
	}
	var retained runtime.CallContext
	first, second, published, handed := fresh(), fresh(), fresh(), fresh()
	borrowed := &countingCursor{values: ints(1)}

	_, err = invocation.Invoke(ctx, owner, func(call runtime.CallContext) (runtime.Value, error) {
		retained = call
		cursor, err := runtime.OpenCursor(call, first)
		if err != nil {
			return nil, err
		}

		// The account is full: a second fresh cursor is refused before its
		// factory runs, while borrowed traversal still works.
		if _, err := runtime.OpenCursor(call, second); !errors.Is(err, runtime.ErrAcquisitionLimit) || second.opens != 0 {
			t.Fatalf("second open = %v, opens = %d", err, second.opens)
		}

		if err := runtime.ForEach(call, borrowedSource(borrowed), visitAll); err != nil || borrowed.closes != 0 {
			t.Fatalf("borrowed traversal at capacity = %v, closes = %d", err, borrowed.closes)
		}

		if err := cursor.Close(); err != nil || first.last.closes != 1 {
			t.Fatalf("close = %v, closes = %d", err, first.last.closes)
		}

		// Settlement returned the slot.
		cursor, err = runtime.OpenCursor(call, published)
		if err != nil {
			return nil, err
		}

		if err := cursor.Publish(); err != nil {
			return nil, err
		}

		if err := cursor.Close(); err != nil || published.last.closes != 0 {
			t.Fatalf("close after publish = %v, closes = %d", err, published.last.closes)
		}

		return runtime.None, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := runtime.OpenCursor(retained, fresh()); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatalf("retained context opened a cursor: %v", err)
	}

	// The published cursor belongs to the execution and is released once with it.
	if err := owner.Drain(); err != nil || published.last.closes != 1 {
		t.Fatalf("drain = %v, published closes = %d", err, published.last.closes)
	}

	owner, err = ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	var result ownership.Owner
	_, err = invocation.Invoke(ctx, owner, func(call runtime.CallContext) (runtime.Value, error) {
		cursor, err := runtime.OpenCursor(call, handed)
		if err != nil {
			return nil, err
		}

		result, err = owner.Handoff()
		if err != nil {
			return nil, err
		}

		if err := cursor.Publish(); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatalf("publish after handoff = %v", err)
		}

		if err := cursor.Close(); err != nil || handed.last.closes != 1 {
			t.Fatalf("private close after handoff = %v, closes = %d", err, handed.last.closes)
		}

		return runtime.None, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := result.Drain(); err != nil || handed.last.closes != 1 {
		t.Fatalf("result drain = %v, closes = %d", err, handed.last.closes)
	}
}

func TestRepeatedFreshTraversalsReleasePromptly(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	src := freshSource(func() *countingCursor { return &countingCursor{values: ints(1, 2)} })
	_, err = invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (runtime.Value, error) {
		for i := 0; i < 1000; i++ {
			if err := runtime.ForEach(call, src, visitAll); err != nil {
				return nil, err
			}
		}

		return runtime.None, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if src.opens != 1000 || src.peak != 1 || src.live != 0 {
		t.Fatalf("opens=%d peak=%d live=%d", src.opens, src.peak, src.live)
	}

	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
}

// Both loan paths, the undeclared native array and a declared borrowed grant,
// cost the traversal nothing beyond the producer's own iterator.
func TestForEachBorrowedPathAllocations(t *testing.T) {
	ctx := t.Context()
	array := runtime.NewArrayWith(runtime.Int(1), runtime.Int(2), runtime.Int(3))
	declared := &grantSource{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.BorrowedCursor(runtime.NewArrayIterator(array)), nil
	}}
	for name, source := range map[string]runtime.Iterable{"undeclared array": array, "declared borrowed grant": declared} {
		allocations := testing.AllocsPerRun(200, func() {
			if err := runtime.ForEach(ctx, source, visitAll); err != nil {
				t.Fatal(err)
			}
		})
		if allocations > 1 {
			t.Fatalf("ForEach over the %s allocated %.0f times, want the iterator only", name, allocations)
		}
	}
}

// Native collections stay undeclared so that a type embedding one and
// overriding Iterate keeps control of its traversal; their iterators are loans.
func TestNativeCollectionsLendTheirIterators(t *testing.T) {
	ctx := t.Context()
	for name, source := range map[string]runtime.Iterable{
		"array":  runtime.NewArrayWith(runtime.Int(1), runtime.Int(2)),
		"object": runtime.NewObjectWith(map[string]runtime.Value{"a": runtime.Int(1)}),
		"range":  runtime.NewRange(1, 3),
	} {
		t.Run(name, func(t *testing.T) {
			if _, declared := source.(runtime.CursorProvider); declared {
				t.Fatalf("%T declares a cursor grant", source)
			}

			cursor, err := runtime.OpenCursor(ctx, source)
			if err != nil {
				t.Fatal(err)
			}

			if cursor.Iterator() == nil {
				t.Fatal("no iterator")
			}

			if err := cursor.Close(); err != nil {
				t.Fatal(err)
			}

			legacy, err := source.Iterate(ctx)
			if err != nil || legacy == nil {
				t.Fatalf("legacy iterate = %v, %v", legacy, err)
			}
		})
	}
}

func TestFreshCursorRejectsIsolatedExecution(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}

	outer, permit := invocation.Bind(t.Context(), owner, nil)
	defer permit.Seal()

	for _, ctx := range []context.Context{invocation.Isolate(outer), invocation.Isolate(t.Context())} {
		src := freshSource(func() *countingCursor { return &countingCursor{} })
		_, err := runtime.OpenCursor(ctx, src)
		if !errors.Is(err, runtime.ErrOwnershipUnavailable) || src.opens != 0 {
			t.Fatalf("fresh traversal escaped to standalone: opens=%d error=%v", src.opens, err)
		}
	}
}
