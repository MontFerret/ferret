// Package matrix is the cleanup correctness matrix: every situation in which
// a resource can be created, shared, stored, returned, abandoned or outlive a
// query, executed against whichever Ferret build the module is pointed at.
//
// The matrix reports; it does not assert. Set OWNX1_STRICT=1 to make any
// finding fail the test, which is how a candidate is shown to be clean.
package matrix

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"

	ferret "github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/fake"
	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/harness"
)

// findings collects what went wrong (problems) and what is merely worth
// knowing (notes) in one scenario run.
type findings struct {
	problems []string
	notes    []string
}

func (f *findings) problem(format string, args ...any) {
	f.problems = append(f.problems, fmt.Sprintf(format, args...))
}

func (f *findings) note(format string, args ...any) {
	f.notes = append(f.notes, fmt.Sprintf(format, args...))
}

func (f *findings) verdict() string {
	if len(f.problems) == 0 {
		return "ok"
	}

	return strings.Join(f.problems, " ")
}

func TestMatrix(t *testing.T) {
	impl := os.Getenv("OWNX1_IMPL")
	if impl == "" {
		impl = "unlabelled"
	}

	var report strings.Builder

	fmt.Fprintf(&report, "# OWN.X1 cleanup matrix\n# implementation: %s\n# explicit acquisition-site registration: %v\n", impl, harness.Explicit)
	fmt.Fprintf(&report, "# columns: id | path | verdict | open at run-return/settled/end | peak open | close order | notes | title\n")

	total, clean := 0, 0

	for _, sc := range scenarios {
		for _, path := range []string{"engine", "vm"} {
			if sc.path != "" && sc.path != path {
				continue
			}

			w := harness.NewWorld()
			out := execute(w, sc, path)
			f := judge(w, sc, path, out)

			total++

			if len(f.problems) == 0 {
				clean++
			}

			fmt.Fprintf(&report, "%-4s| %-6s | %-44s | %d/%d/%d | %d | %s | %s | %s\n",
				sc.id, path, f.verdict(),
				out.OpenAtReturn, out.OpenAtSettled, out.OpenAtEnd,
				out.Final.MaxOpen,
				closeOrder(out.Final.CloseOrder),
				strings.Join(f.notes, "; "),
				sc.title)
		}
	}

	fmt.Fprintf(&report, "# clean: %d of %d\n", clean, total)
	t.Log("\n" + report.String())

	if path := os.Getenv("OWNX1_OUT"); path != "" {
		if err := os.WriteFile(path, []byte(report.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if os.Getenv("OWNX1_STRICT") == "1" && clean != total {
		t.Fatalf("%d of %d scenario runs have findings", total-clean, total)
	}
}

func execute(w *harness.World, sc scenario, path string) harness.Outcome {
	if sc.custom != nil {
		return sc.custom(w, path)
	}

	req := harness.Request{Query: sc.query, Timeout: sc.timeout}

	if sc.param {
		req.Params = map[string]runtime.Value{"res": w.Ledger.Open(harness.HostPrefix + "res")}
	}

	if path == "engine" || path == "debug" {
		if sc.options != nil {
			req.EngineOptions = sc.options()
		}

		if path == "debug" {
			req.Abandon, req.Steps = sc.abandon, sc.steps

			return w.RunDebug(req)
		}

		return w.RunEngine(req)
	}

	if sc.inspect {
		req.Inspect = func(root runtime.Value) { useAll(root, 0) }
	}

	return w.RunVM(req)
}

// judge derives the verdict from the ledger alone.
func judge(w *harness.World, sc scenario, path string, out harness.Outcome) *findings {
	f := &findings{}

	switch {
	case out.Panic != "" && sc.panics:
		f.note("panic reached the caller")
	case out.Panic != "":
		f.problem("PANIC-ESCAPED")
	case sc.panics:
		f.note("panic reported as an error")
	}

	switch {
	case sc.panics:
		// The outcome is a panic or an error; either is acceptable.
	case sc.wantErr && out.Err == nil:
		f.problem("NO-ERROR")
	case !sc.wantErr && out.Err != nil && !(sc.closeFails && isCleanupError(out.Err)):
		f.problem("FAILED(%s)", firstLine(out.Err.Error()))
	}

	if sc.want != "" && path != "vm" && out.Err == nil && out.Output != sc.want {
		f.problem("OUTPUT(%s)", out.Output)
	}

	var leaked, doubled, borrowed []string

	for name, calls := range out.Final.CloseCalls {
		host := strings.HasPrefix(name, harness.HostPrefix)

		switch {
		case name == sc.keeps:
			if calls > 0 {
				f.problem("CLOSED-KEPT(%s)", name)
			}
		case host && calls > 0:
			borrowed = append(borrowed, name)
		case !host && calls == 0:
			leaked = append(leaked, name)
		case !host && calls > 1:
			doubled = append(doubled, name)
		}
	}

	if len(leaked) > 0 {
		f.problem("LEAK(%s)", joinSorted(leaked))
	}

	if len(doubled) > 0 {
		f.problem("DOUBLE-CLOSE(%s)", joinSorted(doubled))
	}

	if len(borrowed) > 0 {
		f.problem("CLOSED-BORROWED(%s)", joinSorted(borrowed))
	}

	if n := out.Final.UseAfterClose; n > 0 {
		if sc.lateUse {
			f.note("late use rejected by the resource")
		} else {
			f.problem("USE-AFTER-CLOSE(%d)", n)
		}
	}

	if sc.judge != nil {
		sc.judge(f, w, out)
	}

	if out.Err == nil && sc.want == "" && out.Output != "" && len(out.Output) < 40 {
		f.note("out=%s", out.Output)
	}

	return f
}

// useAll uses every fake resource reachable from a live result value.
func useAll(value runtime.Value, depth int) {
	if depth > 8 {
		return
	}

	switch v := value.(type) {
	case *fake.Resource:
		_ = v.Use()
	case runtime.List:
		ctx := context.Background()

		n, err := v.Length(ctx)
		if err != nil {
			return
		}

		for i := runtime.Int(0); i < n; i++ {
			if item, err := v.At(ctx, i); err == nil {
				useAll(item, depth+1)
			}
		}
	case runtime.Map:
		_ = v.ForEach(context.Background(), func(_ context.Context, item, _ runtime.Value) (runtime.Boolean, error) {
			useAll(item, depth+1)

			return true, nil
		})
	}
}

// runSessionTwice reuses one session for two runs. The second run reports how
// many resources of the first are still open.
func runSessionTwice(w *harness.World, _ string) harness.Outcome {
	var out harness.Outcome

	eng, err := w.NewEngine()
	if err != nil {
		out.Err = err

		return w.Finish(out)
	}

	defer eng.Close()

	ctx := context.Background()

	plan, err := eng.Compile(ctx, ferret.NewAnonymousSource(`LET a = OPEN("a") RETURN [USE(a), OPEN_COUNT()]`))
	if err != nil {
		out.Err = err

		return w.Finish(out)
	}

	defer plan.Close()

	session, err := plan.NewSession(ctx)
	if err != nil {
		out.Err = err

		return w.Finish(out)
	}

	defer session.Close()

	var outputs []string

	for i := 0; i < 2; i++ {
		output, err := session.Run(ctx)
		if err != nil {
			out.Err = err

			break
		}

		content, err := output.Collect(ctx)
		if err != nil {
			out.Err = err
		}

		if content != nil {
			outputs = append(outputs, string(content.Data))
		}

		_ = output.Close()
	}

	out.Output = strings.Join(outputs, " then ")
	out.OpenAtReturn = w.Ledger.OpenCount()
	out.OpenAtSettled = out.OpenAtReturn

	return w.Finish(out)
}

// runParallelSessions runs eight sessions of one plan concurrently.
func runParallelSessions(w *harness.World, _ string) harness.Outcome {
	var out harness.Outcome

	eng, err := w.NewEngine()
	if err != nil {
		out.Err = err

		return w.Finish(out)
	}

	defer eng.Close()

	ctx := context.Background()

	plan, err := eng.Compile(ctx, ferret.NewAnonymousSource(`LET a = OPEN("a") LET b = OPEN("b") RETURN [USE(a), USE(b)]`))
	if err != nil {
		out.Err = err

		return w.Finish(out)
	}

	defer plan.Close()

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []string
	)

	for i := 0; i < 8; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 25; j++ {
				if err := runOnce(ctx, plan); err != nil {
					mu.Lock()
					errs = append(errs, err.Error())
					mu.Unlock()

					return
				}
			}
		}()
	}

	wg.Wait()

	if len(errs) > 0 {
		out.Err = fmt.Errorf("%s", errs[0])
	}

	out.OpenAtReturn = w.Ledger.OpenCount()
	out.OpenAtSettled = out.OpenAtReturn

	return w.Finish(out)
}

func runOnce(ctx context.Context, plan *ferret.Plan) error {
	session, err := plan.NewSession(ctx)
	if err != nil {
		return err
	}

	defer session.Close()

	output, err := session.Run(ctx)
	if err != nil {
		return err
	}

	defer output.Close()

	_, err = output.Collect(ctx)

	return err
}

// isCleanupError reports whether err is the report of a failed cleanup rather
// than a failed query.
func isCleanupError(err error) bool {
	return errors.Is(err, harness.ErrCloseFailed) || errors.Is(err, fake.ErrClosePanic)
}

func closeOrder(order []string) string {
	if len(order) > 8 {
		return fmt.Sprintf("%s,+%d", strings.Join(order[:6], ","), len(order)-6)
	}

	return strings.Join(order, ",")
}

func joinSorted(names []string) string {
	sort.Strings(names)

	if len(names) > 4 {
		return fmt.Sprintf("%s,+%d", strings.Join(names[:3], ","), len(names)-3)
	}

	return strings.Join(names, ",")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}

	if len(s) > 40 {
		s = s[:40]
	}

	return s
}
