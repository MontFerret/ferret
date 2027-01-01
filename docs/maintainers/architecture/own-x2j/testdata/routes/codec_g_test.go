package engine

import (
	"context"
	stdjson "encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	ej "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	em "github.com/MontFerret/ferret/v2/pkg/encoding/msgpack"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func TestJCodec(t *testing.T) {
	for _, tc := range []struct {
		name string
		base encoding.Codec
		want string
	}{
		{"json", ej.Default, `["loan","fresh"]`},
		{"pack", em.Default, "\x92\xa4loan\xa5fresh"},
		{"hook", ej.Default, `["loan",`},
		{"nan", ej.Default, `["loan","fresh",`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loan := &outputIteratorLeaf{text: "loan"}
			var fresh *outputIteratorLeaf
			var events []string
			var starts, live, peak int
			failure := errors.New("decorator fault")
			codec := tc.base
			if tc.name == "hook" {
				configured := codec.EncodeWith().PreHook(func(c context.Context, v runtime.Value) error {
					if v != fresh {
						return nil
					}
					if live != 1 || fresh.closes != 0 || loan.marshals != 1 {
						t.Fatal("wrong hook point")
					}
					_, err := sdk.Acquire(c, func(context.Context) (int, func() error, error) {
						starts++
						live++
						peak = live
						events = append(events, "hook-open")
						return 3, func() error { live--; events = append(events, "hook-close"); return nil }, nil
					})
					if err != nil {
						return err
					}
					return failure
				}).Encoder().(encoding.Codec)
				codec = hookOwnershipCodec{Codec: configured}
			}
			eng := mustNewEngine(t, WithRuntimeParam("loan", loan), WithEncodingCodec(codec.ContentType(), codec), WithFunctionsRegistrar(func(ns runtime.Namespace) {
				ns.Function().A1().Add("MIXJ", func(c context.Context, v runtime.Value) (runtime.Value, error) {
					if v != loan {
						t.Fatal("loan mismatch")
					}
					owned, err := sdk.Acquire(c, func(context.Context) (runtime.Value, func() error, error) {
						starts++
						live++
						peak = live
						events = append(events, "run-open")
						fresh = &outputIteratorLeaf{text: "fresh", onClose: func() { live--; events = append(events, "run-close") }}
						return fresh, fresh.Close, nil
					})
					if err != nil {
						return nil, err
					}
					if tc.name == "nan" {
						return runtime.NewArrayWith(v, owned, runtime.NaN()), nil
					}
					return runtime.NewArrayWith(v, owned), nil
				})
			}))
			defer eng.Close()
			plan := mustCompilePlan(t, eng, "RETURN MIXJ(@loan)")
			defer plan.Close()
			session := mustNewSession(t, plan, WithOutputContentType(codec.ContentType()))
			defer session.Close()
			out, err := session.Run(t.Context())
			if err != nil || out == nil {
				t.Fatalf("run: %v", err)
			}
			content, err := out.Collect(t.Context())
			closeErr := out.Close()
			if content == nil || fresh == nil {
				t.Fatalf("content=%v, err=%v", content, err)
			}
			t.Logf("starts=%d peak=%d events=%v live=%d loanReads=%d freshReads=%d loanReleases=%d freshReleases=%d bytes=%x known=%v err=%v", starts, peak, events, live, loan.marshals, fresh.marshals, loan.closes, fresh.closes, content.Data, content.Metadata.LengthKnown, err)
			var unsupported *stdjson.UnsupportedValueError
			expected := []string{"run-open", "run-close"}
			reads := 1
			if tc.name == "hook" {
				reads = 0
				expected = []string{"run-open", "hook-open", "hook-close", "run-close"}
				if !errors.Is(err, failure) {
					t.Error("lost hook failure")
				}
			} else if tc.name == "nan" {
				if !errors.As(err, &unsupported) || unsupported.Str != "NaN" {
					t.Error("lost non-finite failure")
				}
			} else if err != nil {
				t.Error(err)
			}
			if !slices.Equal(events, expected) || live != 0 || starts != len(expected)/2 || peak != starts || loan.closes != 0 || fresh.closes != 1 || loan.marshals != 1 || fresh.marshals != reads || closeErr != nil || string(content.Data) != tc.want || content.Metadata.LengthKnown != (err == nil) {
				t.Error("ownership, prefix or phase mismatch")
			}
			if b, err := loan.MarshalJSON(); err != nil || string(b) != `"loan"` {
				t.Error("borrow unusable")
			}
		})
	}
}
