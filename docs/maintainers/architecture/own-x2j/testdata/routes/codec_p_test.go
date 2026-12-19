package engine

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func TestJCodecAdmission(t *testing.T) {
	loan := &outputIteratorLeaf{text: "loan"}
	var starts, calls int
	var refusal error
	eng := mustNewEngine(t, WithRuntimeParam("loan", loan), WithFunctionsRegistrar(func(ns runtime.Namespace) {
		ns.Function().A1().Add("MIXJ", func(c runtime.CallContext, v runtime.Value) (runtime.Value, error) {
			calls++
			if v != loan {
				t.Fatal("loan mismatch")
			}
			_, refusal = sdk.AcquireHost(c, func() (*outputIteratorLeaf, error) {
				starts++
				return &outputIteratorLeaf{text: "fresh"}, nil
			})
			return runtime.None, refusal
		})
	}))
	defer eng.Close()
	plan := mustCompilePlan(t, eng, "RETURN MIXJ(@loan)")
	defer plan.Close()
	session := mustNewSession(t, plan)
	defer session.Close()
	out, err := session.Run(t.Context())
	if out != nil {
		defer out.Close()
	}
	t.Logf("calls=%d starts=%d refusal=%v loanReleases=%d run=%v", calls, starts, refusal, loan.closes, err)
	if calls != 1 || starts != 0 || !errors.Is(refusal, runtime.ErrOwnershipUnavailable) || loan.closes != 0 || !errors.Is(err, runtime.ErrOwnershipUnavailable) {
		t.Fatal("expected pre-open refusal")
	}
}
