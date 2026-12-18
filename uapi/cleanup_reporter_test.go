package uapi

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/api"

	"github.com/MontFerret/ferret/v2/pkg/engine"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	recoveringCursorSource struct {
		*runtime.Array
		read    error
		release error
		closes  int
	}

	recoveringCursor struct{ source *recoveringCursorSource }
)

func (s *recoveringCursorSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		return recoveringCursor{source: s}, nil
	}), nil
}

func (c recoveringCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	panic(c.source.read)
}

func (c recoveringCursor) Close() error {
	c.source.closes++
	return c.source.release
}

func TestSuccessfulHostCleanupUsesNativeAndUniversalOutput(t *testing.T) {
	for _, level := range []engine.OptimizationLevel{engine.OptimizationNone, engine.OptimizationBasic, engine.OptimizationFull} {
		t.Run(level.String(), func(t *testing.T) { testSuccessfulHostCleanupOutput(t, level) })
	}
}

type partialCleanupJSON struct {
	runtime.Value
	err error
}

func (v partialCleanupJSON) MarshalJSON() ([]byte, error) { return nil, v.err }

func testSuccessfulHostCleanupOutput(t *testing.T, level engine.OptimizationLevel) {
	t.Helper()

	for _, portable := range []bool{false, true} {
		t.Run(map[bool]string{false: "native", true: "universal"}[portable], func(t *testing.T) {
			read, release := errors.New("read panic"), errors.New("cursor release")
			cursor := &recoveringCursorSource{Array: runtime.NewArray(0), read: read, release: release}
			var reports []error
			var calls int
			encodeErr := errors.New("cannot encode the second array element")
			opts := []engine.Option{
				engine.WithOptimizationLevel(level),
				engine.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }),
				engine.WithFunctionsRegistrar(func(ns runtime.Namespace) {
					ns.Function().A0().Add("BAD", func(runtime.CallContext) (runtime.Value, error) {
						return partialCleanupJSON{Value: runtime.Int(0), err: encodeErr}, nil
					})
					ns.Function().A0().Add("STEP", func(ctx runtime.CallContext) (value runtime.Value, err error) {
						calls++
						defer func() {
							if payload := recover(); payload == read {
								value = runtime.Int(42)
							} else if payload != nil {
								panic(payload)
							}
						}()
						err = runtime.ForEach(ctx, cursor, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
							return true, nil
						})
						return runtime.None, err
					})
				}),
			}
			var run func(string) (api.Output, error)
			if portable {
				instance, err := New("test-core-version", opts...)
				if err != nil {
					t.Fatal(err)
				}
				defer instance.Close()
				run = func(query string) (api.Output, error) {
					return instance.Run(t.Context(), api.NewAnonymousSource(query))
				}
			} else {
				instance, err := engine.New(opts...)
				if err != nil {
					t.Fatal(err)
				}
				defer instance.Close()
				run = func(query string) (api.Output, error) { return instance.Run(t.Context(), source.NewAnonymous(query)) }
			}
			for _, operation := range []string{"collect", "consume", "close unread", "partial"} {
				t.Run(operation, func(t *testing.T) {
					before := calls
					query := "RETURN STEP()?"
					if operation == "partial" {
						query = "RETURN [STEP()?, BAD()]"
					}
					out, err := run(query)
					if err != nil || out == nil {
						t.Fatalf("output=%v err=%v", out, err)
					}
					switch operation {
					case "collect":
						content, err := out.Collect(t.Context())
						if content == nil || string(content.Data) != "42" || !errors.Is(err, release) {
							t.Fatalf("collect content=%v err=%v", content, err)
						}
					case "partial":
						content, err := out.Collect(t.Context())
						if content == nil || string(content.Data) != "[42," || content.Metadata.LengthKnown ||
							!errors.Is(err, encodeErr) || !errors.Is(err, release) {
							t.Fatalf("partial content=%v err=%v", content, err)
						}
					case "consume":
						var bytes []byte
						err := out.Consume(t.Context(), func(_ context.Context, data []byte) error {
							bytes = append(bytes, data...)
							return nil
						})
						if string(bytes) != "42" || !errors.Is(err, release) {
							t.Fatalf("consume bytes=%q err=%v", bytes, err)
						}
					}
					if err := out.Close(); !errors.Is(err, release) || errors.Is(err, encodeErr) ||
						cursor.closes != before+1 || calls != before+1 || len(reports) != 0 {
						t.Fatalf("close err=%v cursor releases=%d reports=%v", err, cursor.closes-before, reports)
					}
				})
			}
		})
	}
}

type reporterResource struct {
	runtime.Value
	closeErr error
	closes   *int
}

func (r *reporterResource) ResourceID() uint64 { return 1 }

func (r *reporterResource) Close() error {
	*r.closes++

	return r.closeErr
}

// The Universal adapter passes the native cleanup reporter through. A work
// panic that leaves a portable run still releases the result it produced, and
// the release failure the panic cannot carry reaches the configured reporter
// once.
func TestRuntimeForwardsCleanupErrorReporter(t *testing.T) {
	payload, releaseErr := errors.New("after-run hook panicked"), errors.New("release failed")

	var (
		reported []error
		closes   int
	)

	portable, err := New("test-core-version",
		engine.WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
		engine.WithFunctionsRegistrar(func(ns runtime.Namespace) {
			ns.Function().A0().Add("OPEN", func(runtime.CallContext) (runtime.Value, error) {
				return &reporterResource{Value: runtime.String("open"), closeErr: releaseErr, closes: &closes}, nil
			})
		}),
		engine.WithAfterRunHook(func(context.Context, error) error { panic(payload) }),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = portable.Close() })

	recovered := func() (recovered any) {
		defer func() { recovered = recover() }()

		_, _ = portable.Run(t.Context(), api.NewAnonymousSource("RETURN OPEN()"))

		return nil
	}()
	if recovered != payload {
		t.Fatalf("recovered %v, want the hook's payload", recovered)
	}

	if closes != 1 || len(reported) != 1 || !errors.Is(reported[0], releaseErr) {
		t.Fatalf("closes=%d reported=%v, want one release and its failure reported once", closes, reported)
	}
}
