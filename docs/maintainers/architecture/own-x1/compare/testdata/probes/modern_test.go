// Package ownx1_test compares observed raw VM outcomes across two source archives.
package ownx1_test

import (
	"errors"

	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func levels(t *testing.T, test func(*testing.T, compiler.OptimizationLevel)) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(level.String(), func(t *testing.T) { test(t, level) })
	}
}

// Record release timing separately at Run, Result.Close (twice) and VM.Close.
// The callback inspects the root only while the result is open.
func observe(
	t *testing.T,
	level compiler.OptimizationLevel,
	query string,
	target *handle,
	inspect func(runtime.Value, error),
	opts ...vm.EnvironmentOption,
) [4]int32 {
	t.Helper()
	c, err := compiler.New(compiler.WithOptimizationLevel(level))
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Compile(t.Context(), source.NewAnonymous(query))
	if err != nil {
		t.Fatal(err)
	}
	if p.Metadata.OptimizationLevel != int(level) {
		t.Fatalf("effective level = %v", p.Metadata.OptimizationLevel)
	}
	if len(p.CatchTable) > 0 {
		var closes []int
		for i, op := range p.Bytecode {
			if op.Opcode == bytecode.OpClose {
				closes = append(closes, i)
			}
		}
		t.Logf("catch=%v closePC=%v", p.CatchTable, closes)
	}
	env, err := vm.NewEnvironment(opts)
	if err != nil {
		t.Fatal(err)
	}
	machine, err := vm.New(p)
	if err != nil {
		t.Fatal(err)
	}
	result, err := machine.Run(t.Context(), env)
	counts := [4]int32{target.closes.Load()}
	if (err == nil) != (result != nil) {
		t.Errorf("result=%v err=%v", result, err)
	}
	var root runtime.Value
	if result != nil {
		root = result.Root()
	}
	inspect(root, err)
	for i := 1; i <= 2; i++ {
		if result != nil {
			if err := result.Close(); err != nil {
				t.Errorf("result close %d: %v", i, err)
			}
		}
		counts[i] = target.closes.Load()
	}
	if err := machine.Close(); err != nil {
		t.Errorf("vm close: %v", err)
	}
	counts[3] = target.closes.Load()
	t.Logf("%q root=%T error=%t closes=%v", query, root, err != nil, counts)
	return counts
}

func TestModernAliases(t *testing.T) {
	levels(t, func(t *testing.T, level compiler.OptimizationLevel) {
		for _, expr := range []string{"ACQUIRE()", "@handle"} {
			for _, tc := range []struct {
				name, query              string
				graph                    bool
				freshCloses, paramCloses int32
			}{
				{"direct", "RETURN " + expr, false, 1, 0},
				{"echo", "RETURN ECHOX(" + expr + ")", false, 1, 1},
				{"identity", "FUNC ident(x) => x RETURN ident(" + expr + ")", false, 1, 0},
				{"nested", "LET a = " + expr + " RETURN ECHOX({left: [a], right: a})", true, 0, 0},
				{"graph", "FUNC ident(x) => x LET a = ident(" + expr + ") RETURN ECHOX({left: [a], right: a})", true, 0, 0},
				{"wrapped", "FUNC wrap(x) => {left: [x], right: x} RETURN ECHOX(wrap(" + expr + "))", true, 1, 0},
			} {
				t.Run(expr+"/"+tc.name, func(t *testing.T) {
					h := new(handle)
					acquisitions := 0
					var input vm.EnvironmentOption
					if expr == "@handle" {
						input = vm.WithParam("handle", h)
					} else {
						input = vm.WithFunction("ACQUIRE", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
							acquisitions++
							return h, nil
						})
					}
					echo := vm.WithFunction("ECHOX", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
						return args[0], nil
					})
					counts := observe(t, level, tc.query, h, func(root runtime.Value, err error) {
						if err != nil {
							t.Error(err)
							return
						}
						if !tc.graph {
							if root != h {
								t.Errorf("unexpected identity %T", root)
							}
							return
						}
						obj, ok := root.(runtime.KeyReadable)
						if !ok {
							t.Errorf("unexpected graph %T", root)
							return
						}
						left, e1 := obj.Get(t.Context(), runtime.String("left"))
						right, e2 := obj.Get(t.Context(), runtime.String("right"))
						list, ok := left.(runtime.IndexReadable)
						if !ok {
							t.Errorf("unexpected left %T", left)
							return
						}
						item, e3 := list.At(t.Context(), 0)
						if item != h || right != h || errors.Join(e1, e2, e3) != nil {
							t.Errorf("left[0]=%T right=%T errors=%v", item, right, errors.Join(e1, e2, e3))
						}
					}, input, echo)
					// These are observations for these two archives, including the
					// inconsistent handling of aliases. They do not specify policy.
					if expr == "ACQUIRE()" && acquisitions != 1 {
						t.Errorf("ACQUIRE calls = %d", acquisitions)
					}
					n := tc.freshCloses
					if expr == "@handle" {
						n = tc.paramCloses
					}
					want := [4]int32{0, n, n, n}
					if counts != want {
						t.Errorf("closes = %v, want %v", counts, want)
					}
				})
			}
		}
	})
}

func TestModernLoop(t *testing.T) {
	fault := errors.New("second Next")
	levels(t, func(t *testing.T, level compiler.OptimizationLevel) {
		for _, tc := range []struct {
			name, query  string
			second       error
			calls, reads int
			rows         runtime.Int
		}{
			{"caught", "RETURN (FOR x IN @src RETURN FAILX())?", nil, 1, 1, 0},
			{"caught_limit", "RETURN (FOR x IN @src LIMIT 1 RETURN FAILX())?", nil, 1, 1, 0},
			{"eof", "RETURN (FOR x IN @src RETURN x)", nil, 0, 4, 3},
			{"limit", "RETURN (FOR x IN @src LIMIT 1 RETURN x)", nil, 0, 2, 1},
			{"next", "RETURN (FOR x IN @src RETURN x)", fault, 0, 2, 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := &iterable{cursor: cursor{second: tc.second}}
				calls := 0
				fail := vm.WithFunction("FAILX", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
					calls++
					return runtime.None, errors.New("body failure")
				})
				counts := observe(t, level, tc.query, &s.cursor.handle, func(root runtime.Value, err error) {
					if !errors.Is(err, tc.second) {
						t.Errorf("run error=%v", err)
						return
					}
					if tc.second != nil {
						return
					}
					list, ok := root.(runtime.List)
					if !ok {
						t.Errorf("expected list, got %T", root)
						return
					}
					if n, err := list.Length(t.Context()); err != nil || n != tc.rows {
						t.Errorf("length=%d err=%v", n, err)
					}
				}, vm.WithParam("src", s), fail)
				want := [4]int32{1, 1, 1, 1}
				if tc.name == "caught_limit" {
					want[0] = 0
				}
				if counts != want {
					t.Errorf("closes = %v, want %v", counts, want)
				}
				t.Logf("opens=%d reads=%d calls=%d sourceCloses=%d", s.opens, s.cursor.reads, calls, s.closes.Load())
				if calls != tc.calls || s.opens != 1 || s.cursor.reads != tc.reads || s.closes.Load() != 0 {
					t.Error("unexpected traversal")
				}
			})
		}
	})
}

func TestModernWaitFor(t *testing.T) {
	fault := errors.New("stream failed")
	levels(t, func(t *testing.T, level compiler.OptimizationLevel) {
		for _, tc := range []struct {
			name    string
			message runtime.Message
			want    error
		}{
			{"event", runtime.NewValueMessage(runtime.Int(3)), nil},
			{"eof", nil, nil},
			{"error", runtime.NewErrorMessage(fault), fault},
		} {
			t.Run(tc.name, func(t *testing.T) {
				o := &observable{stream: stream{messages: make(chan runtime.Message, 1)}}
				if tc.message != nil {
					o.stream.messages <- tc.message
				}
				close(o.stream.messages)
				counts := observe(t, level, `RETURN WAITFOR EVENT "test" IN @obs TIMEOUT 1s`, &o.stream.handle, func(root runtime.Value, err error) {
					var want runtime.Value = runtime.None
					if tc.name == "event" {
						want = runtime.Int(3)
					}
					if !errors.Is(err, tc.want) || tc.want == nil && root != want {
						t.Errorf("root=%v err=%v", root, err)
					}
				}, vm.WithParam("obs", o))
				if counts != [4]int32{1, 1, 1, 1} {
					t.Errorf("stream closes = %v", counts)
				}
				t.Logf("opens=%d reads=%d sourceCloses=%d", o.opens, o.stream.reads.Load(), o.closes.Load())
				if o.opens != 1 || o.stream.reads.Load() != 1 || o.closes.Load() != 0 {
					t.Error("unexpected subscription")
				}
			})
		}
	})
}

// TestModernTwoFaults reports whether a release failure survives alongside
// a primary Next fault. Compare the cleanupMatch field between snapshots.
func TestModernTwoFaults(t *testing.T) {
	levels(t, func(t *testing.T, level compiler.OptimizationLevel) {
		read, release := errors.New("second Next"), errors.New("cursor release")
		s := &iterable{}
		s.cursor.second = read
		s.cursor.closeErr = release
		counts := observe(t, level, "RETURN (FOR x IN @src RETURN x)", &s.cursor.handle, func(root runtime.Value, err error) {
			t.Logf("readMatch=%t cleanupMatch=%t", errors.Is(err, read), errors.Is(err, release))
			if root != nil || !errors.Is(err, read) {
				t.Errorf("run = %v, %v", root, err)
			}
		}, vm.WithParam("src", s))
		if counts != [4]int32{1, 1, 1, 1} || s.opens != 1 || s.cursor.reads != 2 || s.closes.Load() != 0 {
			t.Error("unexpected traversal or cleanup")
		}
	})
}

func TestModernValueError(t *testing.T) {
	levels(t, func(t *testing.T, level compiler.OptimizationLevel) {
		for _, query := range []string{"RETURN BOTHX()", "RETURN BOTHX()?"} {
			t.Run(query, func(t *testing.T) {
				h, fault := new(handle), errors.New("value and error")
				calls := 0
				both := vm.WithFunction("BOTHX", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
					calls++
					return h, fault
				})
				counts := observe(t, level, query, h, func(root runtime.Value, err error) {
					if query == "RETURN BOTHX()?" {
						if root != runtime.None || err != nil {
							t.Errorf("protected = %v, %v", root, err)
						}
					} else if root != nil || !errors.Is(err, fault) {
						t.Errorf("unprotected = %v, %v", root, err)
					}
				}, both)
				if calls != 1 || counts != [4]int32{} {
					t.Errorf("calls=%d closes=%v", calls, counts)
				}
			})
		}
	})
}
