package ownx1_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestPublic(t *testing.T) {
	for _, tc := range []struct {
		query, want          string
		calls, reads, closes int
	}{
		{"RETURN @h", "42", 0, 1, 1},
		{"RETURN [@h,@h]", "[42,42]", 0, 2, 1},
		{"RETURN OPENX()", "42", 1, 1, 1},
		{"LET x = OPENX() RETURN [x,x]", "[42,42]", 1, 2, 1},
		{"LET x = OPENX() LET a = [x] RETURN 7", "7", 1, 0, 0},
	} {
		query := tc.query
		t.Run(query, func(t *testing.T) {
			calls := 0
			v := &publicValue{Value: runtime.String("live")}
			engine, err := ferret.New(ferret.WithFunctionsRegistrar(func(ns runtime.Namespace) {
				ns.Function().A0().Add("OPENX", func(runtime.CallContext) (runtime.Value, error) { calls++; return v, nil })
			}))
			if err != nil {
				t.Fatal(err)
			}

			ctx := t.Context()
			var opts []ferret.SessionOption
			if tc.calls == 0 {
				opts = append(opts, ferret.WithSessionRuntimeParam("h", v))
			}
			out, err := engine.Run(ctx, source.NewAnonymous(query), opts...)
			if err != nil {
				t.Fatal(err)
			}

			onReturn := v.closes
			content, err := out.Collect(ctx)
			if err != nil {
				t.Fatal(err)
			}

			afterCollect := v.closes
			if err := out.Close(); err != nil {
				t.Fatal(err)
			}

			if err := engine.Close(); err != nil {
				t.Fatal(err)
			}

			if calls != tc.calls || string(content.Data) != tc.want || v.reads != tc.reads || onReturn != tc.closes || afterCollect != tc.closes || v.closes != tc.closes {
				t.Errorf("unexpected lifecycle, factory called %d times", calls)
			}

			t.Logf("bytes=%q reads=%d closes at return/collect/shutdown=%d/%d/%d", content.Data, v.reads, onReturn, afterCollect, v.closes)
		})
	}
}
