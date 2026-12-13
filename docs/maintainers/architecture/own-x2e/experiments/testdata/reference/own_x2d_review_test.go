//go:build ownx2d_managed

// Review probes for MontFerret/ferret #1198 at c99aed82dd381b7eff5e60748b81e2ffeb4a19e9.
// Place in docs/maintainers/architecture/own-x2d/experiments/qual/.
// From experiments/ set work to the absolute path of the disposable work
// directory used by the pinned x2d driver. Use its B4 modfile and S3 mode.
//
//	OWNX2D_SCOPE=s3 go test -race -count=1 -v -modfile="$work/mods/b4.mod" -tags=ownx2d_managed,ownx2d_stripped -run '^TestReview' ./qual
//
// These are proposed regression assertions. Failures on this revision are
// intentional. Cases that tighten a contract or probe an excluded path are
// marked separately. They are not part of the original qualification count.
package qual

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/fixture"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2d/experiments/harness"
	"github.com/MontFerret/ferret/v2/pkg/engine"
	"github.com/MontFerret/ferret/v2/pkg/own"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// The first reservation of a scope need not coincide with its creation.
// A dependent registered after its parent must still see the parent live.
// Exercise terminal cleanup of outstanding scopes, which B4 explicitly supports.
func TestReviewNestedTerminalOrder(t *testing.T) {
	for _, end := range []string{"abort", "handoff", "enclosing-end"} {
		t.Run(end, func(t *testing.T) {
			root, exec := own.Begin(context.Background())
			defer exec.Abort()
			base, outer := sdk.OpenScope(root)
			parent, _ := sdk.OpenScope(base)
			child, _ := sdk.OpenScope(parent)
			w := fixture.NewWorld()
			if _, err := sdk.Acquire(child, w.Open("scratch")); err != nil {
				t.Fatal(err)
			}
			p, err := sdk.Acquire(parent, w.Open("parent"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sdk.Acquire(child, func(ctx context.Context) (*fixture.Handle, func() error, error) {
				h, release, err := w.Open("child")(ctx)
				return h, func() error { return errors.Join(p.Use(), release()) }, err
			}); err != nil {
				t.Fatal(err)
			}
			switch end {
			case "abort":
				err = exec.Abort()
			case "handoff":
				var result *own.Result
				result, err = exec.Handoff()
				if result != nil {
					err = errors.Join(err, result.Close())
				}
			case "enclosing-end":
				err = outer.End()
			}
			if err != nil || !w.Before("release:child", "release:parent") {
				t.Fatalf("dependent must close while parent is usable, got %v, events %v", err, w.Events())
			}
		})
	}
}

// A successful sdk.Acquire has already transferred the duty to the
// operation before a later panic in Iterate or New. Recover in host Go
// code so root termination cannot hide the missing operation cleanup.
type reviewPanicList struct {
	*runtime.Array
	w *fixture.World
}

func (l *reviewPanicList) New(ctx context.Context) (runtime.List, error) {
	if _, err := sdk.Acquire(ctx, l.w.Open("backing")); err != nil {
		return nil, err
	}
	l.w.Retain(ctx)
	panic(fixture.ErrBoom)
}

func TestReviewRecoveredInitialization(t *testing.T) {
	for _, kind := range []string{"ForEach", "Reverse"} {
		t.Run(kind, func(t *testing.T) {
			ctx, exec := own.Begin(context.Background(), own.WithLimit(1))
			defer exec.Abort()
			w := fixture.NewWorld()
			func() {
				defer func() {
					if recover() != fixture.ErrBoom {
						t.Fatal("expected initialization panic")
					}
				}()
				if kind == "Reverse" {
					_, _ = collections.Reverse(ctx, &reviewPanicList{runtime.NewArrayWith(runtime.Int(1)), w})
					return
				}
				table := &fixture.Table{W: w, Name: "cursor", Rows: 1, OnIterate: func(c context.Context) { w.Retain(c); panic(fixture.ErrBoom) }}
				_ = runtime.ForEach(ctx, table, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return true, nil })
			}()
			live := w.Active()
			saved := w.Retained(0)
			stillManaged := own.Managed(saved)
			if saved == nil || w.Opens() != 1 {
				t.Fatal("setup failed")
			}
			_, err := sdk.Acquire(ctx, w.Open("next"))
			if live != 0 || stillManaged || err != nil {
				t.Fatalf("after recovery: active=%d, scope still valid=%v, next open=%v, events=%v", live, stillManaged, err, w.Events())
			}
		})
	}
}

// Proposed safety requirement for explicit release. The existing tests
// check the opposite direction, where the terminal waits for early release.
func TestReviewReleaseDuringDependentFactory(t *testing.T) {
	synctest.Test(t, reviewDependentFactory)
}

func reviewDependentFactory(t *testing.T) {
	ctx, exec := own.Begin(context.Background())
	defer exec.Abort()
	w := fixture.NewWorld()
	parent, grant, err := sdk.AcquireGrant(ctx, w.Open("parent"))
	if err != nil {
		t.Fatal(err)
	}
	entered, resume := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, e := sdk.Acquire(ctx, func(c context.Context) (*fixture.Handle, func() error, error) {
			close(entered)
			<-resume
			if e := parent.Use(); e != nil {
				return nil, nil, e
			}
			return w.Open("child")(c)
		})
		done <- e
	}()
	<-entered
	// Allow refusal or a release that waits for the factory. The child
	// only needs the parent during initialization.
	released := make(chan error, 1)
	go func() { released <- grant.Release() }()
	synctest.Wait()
	early := parent.Attempts()
	close(resume)
	useErr := <-done
	releaseErr := <-released
	if useErr != nil || early != 0 {
		t.Fatalf("release=%v dependent use=%v events=%v", releaseErr, useErr, w.Events())
	}
}

// Proposed custody rule for the handoff to a raw result. A retained copy
// should not be able to invalidate a result without authority from its owner.
func TestReviewRetainedGrantAfterHandoff(t *testing.T) {
	w := fixture.NewWorld()
	var saved sdk.Grant
	w.SetHook("save", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
		h, g, err := sdk.AcquireGrant(ctx, w.Open("result"))
		saved = g
		return &fixture.Conn{H: h}, err
	})
	m, err := harness.Compile("RETURN HOOK(\"save\", 0)", nil, w.Register)
	if err != nil {
		t.Fatal(err)
	}
	res, err := m.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer res.Close()
	early := saved.Release()
	if err := res.Root().(*fixture.Conn).H.Use(); err != nil {
		t.Fatalf("retained copy released live result: release=%v use=%v events=%v", early, err, w.Events())
	}
}

// Engine output is an acknowledged exclusion. Check what happens to an
// ordinary registered closer, and to an unregistered application loan.
type reviewJSON struct{ *fixture.Conn }

func (j *reviewJSON) Close() error                 { return j.H.Release() }
func (j *reviewJSON) Copy() runtime.Value          { return j }
func (j *reviewJSON) MarshalJSON() ([]byte, error) { return []byte("1"), j.H.Use() }

func TestReviewEngineOutput(t *testing.T) {
	for _, path := range []string{"acquired", "borrowed"} {
		t.Run(path, func(t *testing.T) {
			w := fixture.NewWorld()
			eng, err := engine.New(engine.WithFunctionsRegistrar(func(ns runtime.Namespace) {
				ns.Function().A0().Add("MAKE", func(c context.Context) (runtime.Value, error) {
					if path == "borrowed" {
						return &reviewJSON{&fixture.Conn{H: w.App}}, nil
					}
					return sdk.AcquireCloser(c, func(c context.Context) (*reviewJSON, error) {
						h, _, err := w.Open("managed")(c)
						return &reviewJSON{&fixture.Conn{H: h}}, err
					})
				})
			}))
			if err != nil {
				t.Fatal(err)
			}
			defer eng.Close()
			ctx := context.Background()
			output, err := eng.Run(ctx, source.NewAnonymous("RETURN MAKE()"))
			if err != nil {
				t.Fatal(err)
			}
			content, err := output.Collect(ctx)
			defer output.Close()
			if content == nil || string(content.Data) != "1" {
				t.Fatalf("expected encoded 1, got %v err=%v events=%v", content, err, w.Events())
			}
			if err != nil || w.App.Attempts() != 0 || w.Released("managed") != w.Opens() {
				t.Fatalf("collect=%v application closes=%d managed closes=%d events=%v", err, w.App.Attempts(), w.Released("managed"), w.Events())
			}
		})
	}
}

// New and old conversion entry points both exist on the same raw result.
// Probe the stronger shared one-shot requirement from #1197.
func TestReviewMixedConversion(t *testing.T) {
	m, err := harness.Compile("RETURN 1", nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := m.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	_, err = vm.Materialize(r, func(v runtime.Value) (vm.Materialized[string], error) {
		return vm.Materialized[string]{Value: v.String()}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, end, err := r.ConversionContext(context.Background())
	if err == nil {
		defer end()
		t.Error("ConversionContext accepted after Materialize succeeded")
	}
}

// Compare against #1197's explicit cancellation check on publication.
// These probes test contract choices beyond #1198's expiry-only check.
func TestReviewCancelledPromotion(t *testing.T) {
	for _, path := range []string{"publish", "commit"} {
		t.Run(path, func(t *testing.T) {
			w := fixture.NewWorld()
			root, exec := own.Begin(context.Background())
			defer exec.Abort()
			c, cancel := context.WithCancel(root)
			defer cancel()
			inner, s := sdk.OpenScope(c)
			_, g, err := sdk.AcquireGrant(inner, w.Open("private"))
			if err != nil {
				t.Fatal(err)
			}
			cancel()
			if path == "publish" {
				err = g.Publish()
			} else {
				err = s.Commit()
			}
			if e := s.End(); e != nil {
				t.Fatal(e)
			}
			if err == nil || w.Active() != 0 {
				t.Fatalf("promotion on canceled scope=%v live after End=%d", err, w.Active())
			}
		})
	}
}
