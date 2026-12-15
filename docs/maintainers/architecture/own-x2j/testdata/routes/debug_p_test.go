package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/debugger"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	src "github.com/MontFerret/ferret/v2/pkg/source"
)

func TestJDebugAdmission(t *testing.T) {
	var refusal error
	var attempts, starts, closes, service int
	sentinel := errors.New("service close")
	eng := mustNewEngine(t, WithMaxActiveSessions(1), WithSessionCloseHook(func() error { service++; return sentinel }),
		WithFunctionsRegistrar(func(ns runtime.Namespace) {
			ns.Function().A0().Add("OPENJ", func(c runtime.CallContext) (runtime.Value, error) {
				attempts++
				_, refusal = sdk.AcquireHost(c, func() (*outputIteratorLeaf, error) {
					starts++
					return &outputIteratorLeaf{text: "fresh", onClose: func() { closes++ }}, nil
				})
				return runtime.Int(7), refusal
			})
		}))
	defer eng.Close()
	plan, err := eng.CompileDebug(t.Context(), src.NewAnonymous("LET saved = [7]\nLET fresh = OPENJ()\nRETURN [saved, fresh]"))
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()
	session, err := plan.NewDebugSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	first, err := session.Start(t.Context())
	if err != nil || first == nil || first.Reason != debugger.ReasonEntry {
		t.Fatalf("entry %v %v", first, err)
	}
	event, err := session.Continue(t.Context())
	t.Logf("requests=%d starts=%d releases=%d callback=%v command=%v", attempts, starts, closes, refusal, err)
	if err != nil || event == nil || event.Reason != debugger.ReasonRuntimeError || !errors.Is(refusal, runtime.ErrOwnershipUnavailable) || attempts != 1 || starts != 0 {
		t.Fatalf("stop=%+v err=%v", event, err)
	}
	locals, err := session.Locals(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var ref debugger.ValueReference
	for _, v := range locals {
		if v.Name == "saved" {
			ref = v.Value.Reference
		}
	}
	if ref.Valid() {
		items, err := session.Variables(t.Context(), ref, debugger.VariablePage{})
		if err != nil || len(items) != 1 || items[0].Value.Display != "7" {
			t.Errorf("inspection %v %v", items, err)
		}
	} else {
		t.Error("missing saved handle")
	}
	a, b := session.Close(), session.Close()
	_, stale := session.Variables(t.Context(), ref, debugger.VariablePage{})
	t.Logf("inspectable=%v stop=%v stale=%v serviceCalls=%d close1=%v close2=%v starts=%d", ref.Valid(), event.Error, stale, service, a, b, starts)
	if attempts != 1 || starts != 0 || closes != 0 || stale == nil || !errors.Is(a, sentinel) || !errors.Is(b, sentinel) || service != 1 {
		t.Error("inspection or replay changed")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	next, err := plan.NewDebugSession(ctx)
	if err != nil {
		t.Fatal("permit", err)
	}
	t.Log("second session acquired sole permit")
	if err := next.Close(); !errors.Is(err, sentinel) || service != 2 {
		t.Error("second close", err)
	}
}
