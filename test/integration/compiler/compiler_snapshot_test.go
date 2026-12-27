package compiler_test

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
)

// Compiler snapshots describe everything a caller can observe about compiling
// and running a query: acceptance, diagnostics with byte spans, the effective
// optimization level, bytecode validity, the complete program and, for
// executable cases, the result and the ordered host calls with arguments.
//
// Two revisions behave the same on a corpus when the files they write are
// byte for byte equal. Without any variable the test checks a small corpus
// against itself and across optimization levels. The variables below select
// the larger corpus and write the file:
//
//	FERRET_COMPILER_SNAPSHOT_OUT       file to write, one JSON object per line; also adds the
//	                                   review edits, the scaling shapes and the long
//	                                   generated programs
//	FERRET_COMPILER_SNAPSHOT_COUNT     generated valid queries, and as many malformed ones
//	FERRET_COMPILER_SNAPSHOT_SEED      first generator seed
//	FERRET_COMPILER_SNAPSHOT_QUERIES   file of extra queries, {"id":..,"q":..} per line; they
//	                                   are compiled and never run, at whatever cost their
//	                                   compilation has, so use a file you trust
//	FERRET_COMPILER_SNAPSHOT_JOINS     "1" runs the cases of a known optimizer defect; see
//	                                   snapshotJoinsEnv
//	FERRET_COMPILER_SNAPSHOT_LABELS    "names" keeps label names in the program text; needs OUT
//	FERRET_COMPILER_SNAPSHOT_PROGRAMS  "1" writes the query and the program text beside their
//	                                   hashes; needs OUT
//
// The id of a generated query names its seed and its variant, so an id always
// stands for the same text: "generated/7", "generated-long/7" for a long
// program and "generated-joins/7" with JOINS.
const (
	snapshotOutEnv      = "FERRET_COMPILER_SNAPSHOT_OUT"
	snapshotCountEnv    = "FERRET_COMPILER_SNAPSHOT_COUNT"
	snapshotSeedEnv     = "FERRET_COMPILER_SNAPSHOT_SEED"
	snapshotQueriesEnv  = "FERRET_COMPILER_SNAPSHOT_QUERIES"
	snapshotLabelsEnv   = "FERRET_COMPILER_SNAPSHOT_LABELS"
	snapshotProgramsEnv = "FERRET_COMPILER_SNAPSHOT_PROGRAMS"

	// snapshotJoinsEnv runs the cases that a defect of the peephole pass
	// miscompiles. At Basic and Full the pass merges a constant load into the
	// addition that follows it even when a jump targets the addition, so
	//
	//	LET a = @p
	//	RETURN a + (a > 3 ? a : 1)
	//
	// returns 14 with @p = 7 at None and 8 at Basic and Full. The value on the
	// right of "+" may equally be a MATCH expression, or a variable that the
	// preceding statement bound to either.
	//
	// Without the variable, TestCompilerEvaluationOrder skips its cases of this
	// shape, and generated queries pass such a value through T before adding
	// it. With "1" the cases run, and fail until the optimizer is corrected,
	// and generated queries add the value directly.
	snapshotJoinsEnv = "FERRET_COMPILER_SNAPSHOT_JOINS"

	snapshotDefaultCount = 6
	snapshotDefaultSeed  = 1089
	snapshotMaxCount     = 1_000_000
)

type (
	snapshotCase struct {
		id    string
		query string
		// execute runs the compiled program. mustRun also requires that the
		// query compiles and that the run ends without an error.
		execute bool
		mustRun bool
	}

	// snapshotConfig is what the environment selects.
	snapshotConfig struct {
		out     string
		queries string
		seed    uint64
		count   int
		joins   bool
		options snapshotOptions
	}

	snapshotMode struct {
		compiler *compiler.Compiler
		name     string
		level    compiler.OptimizationLevel
		debug    bool
	}

	snapshotSpan struct {
		Label string `json:"label"`
		Start int    `json:"start"`
		End   int    `json:"end"`
		Main  bool   `json:"main"`
	}

	snapshotDiagnostic struct {
		Kind    string         `json:"kind"`
		Message string         `json:"message"`
		Hint    string         `json:"hint"`
		Note    string         `json:"note"`
		Cause   string         `json:"cause,omitempty"`
		Spans   []snapshotSpan `json:"spans"`
	}

	snapshotRecord struct {
		ID              string               `json:"id"`
		Mode            string               `json:"mode"`
		SourceSHA256    string               `json:"sourceSha256"`
		Source          string               `json:"source,omitempty"`
		CompileError    string               `json:"compileError,omitempty"`
		ValidationError string               `json:"validationError,omitempty"`
		ProgramSHA256   string               `json:"programSha256,omitempty"`
		Program         string               `json:"program,omitempty"`
		Result          string               `json:"result,omitempty"`
		RunError        string               `json:"runError,omitempty"`
		Diagnostics     []snapshotDiagnostic `json:"diagnostics,omitempty"`
		Calls           []string             `json:"calls,omitempty"`
		EffectiveLevel  int                  `json:"effectiveLevel"`
		DebugPoints     int                  `json:"debugPoints"`
		Accepted        bool                 `json:"accepted"`
		Executed        bool                 `json:"executed"`
	}

	snapshotOptions struct {
		labelNames bool
		programs   bool
	}
)

// TestCompilerSnapshots checks that compilation is reproducible and that the
// optimization level and debug information change neither acceptance,
// diagnostics, results nor the host calls a program makes.
func TestCompilerSnapshots(t *testing.T) {
	config := snapshotConfigFromEnv(t)
	outPath, options, seed, count := config.out, config.options, config.seed, config.count

	cases := reviewSnapshotCases(t, outPath != "")

	// TestCompilerScalingWorkloadSemantics already runs the scaling shapes;
	// they join the corpus only when a snapshot file is written.
	if outPath != "" {
		cases = append(cases, scalingSnapshotCases()...)
	}

	cases = append(cases, orderSnapshotCases(config.joins)...)
	cases = append(cases, generatedSnapshotCases(seed, count, config.joins, outPath != "")...)

	if config.queries != "" {
		cases = append(cases, externalSnapshotCases(t, config.queries)...)
	}

	var out *bufio.Writer

	if outPath != "" {
		file, err := os.Create(outPath)
		if err != nil {
			t.Fatal(err)
		}

		out = bufio.NewWriterSize(file, 1<<20)

		defer func() {
			if err := errors.Join(out.Flush(), file.Close()); err != nil {
				t.Error(err)
			}
		}()
	}

	modes := snapshotModes(t)
	accepted, executed := 0, 0

	for _, c := range cases {
		var first snapshotRecord

		for i, mode := range modes {
			record := takeSnapshot(mode, c, options)

			if out != nil {
				line, err := json.Marshal(record)
				if err != nil {
					t.Fatal(err)
				}

				out.Write(line)
				out.WriteByte('\n')
			}

			// A written file is compared with the file of another process, so a
			// second compilation here would only repeat that check.
			if problem := checkSnapshot(mode, c, record, options, out == nil); problem != "" {
				t.Errorf("%s at %s: %s\n%s", c.id, mode.name, problem, c.query)
			}

			if i == 0 {
				first = record

				continue
			}

			if problem := compareSnapshotModes(first, record); problem != "" {
				t.Errorf("%s: %s differs from %s: %s\n%s", c.id, mode.name, modes[0].name, problem, c.query)
			}
		}

		if first.Accepted {
			accepted++
		}

		if first.Executed {
			executed++
		}
	}

	t.Logf("snapshot corpus: %d queries, %d accepted, %d executed, %d modes, seed %d, generated %d",
		len(cases), accepted, executed, len(modes), seed, count)
}

// TestCompilerSnapshotsConcurrent compiles and runs the same queries from
// several goroutines that share one compiler per mode. A compiler holds no
// state between calls, so every goroutine must observe what a single caller
// does. Run it under the race detector.
func TestCompilerSnapshotsConcurrent(t *testing.T) {
	cases := append(orderSnapshotCases(false), generatedSnapshotCases(snapshotDefaultSeed, 4, false, false)...)
	modes := snapshotModes(t)
	want := make([][]snapshotRecord, len(modes))

	for m, mode := range modes {
		for _, c := range cases {
			want[m] = append(want[m], takeSnapshot(mode, c, snapshotOptions{}))
		}
	}

	var workers sync.WaitGroup

	for worker := range 4 {
		workers.Go(func() {
			for m, mode := range modes {
				for i := range cases {
					k := (i + worker*7) % len(cases)

					if got := takeSnapshot(mode, cases[k], snapshotOptions{}); !reflect.DeepEqual(got, want[m][k]) {
						t.Errorf("%s at %s: concurrent compilation differs:\n%+v\n%+v", cases[k].id, mode.name, got, want[m][k])
					}
				}
			}
		})
	}

	workers.Wait()
}

func snapshotModes(t testing.TB) []snapshotMode {
	t.Helper()

	// Source is the input; canonicalProgram renders the other eight fields. A
	// snapshot that left a new field out would call two different programs
	// equal.
	if fields := reflect.TypeFor[bytecode.Program]().NumField(); fields != 9 {
		t.Fatalf("bytecode.Program has %d fields and canonicalProgram renders eight of nine: render the new field there, then update this count", fields)
	}

	levels := spec.AllOptimizationLevels()
	modes := make([]snapshotMode, 0, len(levels)+1)

	for _, level := range levels {
		modes = append(modes, snapshotMode{
			name:     level.String(),
			level:    level,
			compiler: mustNewCompiler(t, compiler.WithOptimizationLevel(level)),
		})
	}

	// Debug information forces the effective level to None.
	return append(modes, snapshotMode{
		name:     "debug",
		level:    compiler.None,
		debug:    true,
		compiler: mustNewCompiler(t, compiler.WithDebugInfo()),
	})
}

func snapshotValue(value runtime.Value) string {
	if value == nil {
		return "nil"
	}

	return runtime.TypeName(runtime.TypeOf(value)) + ":" + value.String()
}

// snapshotCall renders a host call the way a run records it.
func snapshotCall(name string, args ...runtime.Value) string {
	parts := make([]string, len(args))
	for i, arg := range args {
		parts[i] = snapshotValue(arg)
	}

	return name + "(" + strings.Join(parts, ", ") + ")"
}

// snapshotEnvironment provides the parameter @p and the instrumented
// functions: T(id, value) returns value; V, F and ARGS return their argument
// count; SUM adds integers; FAIL(id) fails. Every call is appended to calls
// with its arguments. A program calls them from the goroutine that runs it.
func snapshotEnvironment(calls *[]string) []vm.EnvironmentOption {
	record := func(name string, args []runtime.Value) {
		*calls = append(*calls, snapshotCall(name, args...))
	}
	count := func(name string) vm.EnvironmentOption {
		return vm.WithFunction(name, func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
			record(name, args)

			return runtime.NewInt(len(args)), nil
		})
	}

	return []vm.EnvironmentOption{
		vm.WithParam("p", runtime.NewInt(7)),
		count("V"),
		count("F"),
		count("ARGS"),
		vm.WithFunction("T", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
			record("T", args)

			if len(args) < 2 {
				return runtime.None, nil
			}

			return args[1], nil
		}),
		vm.WithFunction("SUM", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
			record("SUM", args)

			var total runtime.Int

			for _, arg := range args {
				value, ok := arg.(runtime.Int)
				if !ok {
					return runtime.None, fmt.Errorf("SUM: unexpected %s", snapshotValue(arg))
				}

				total += value
			}

			return total, nil
		}),
		vm.WithFunction("FAIL", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
			record("FAIL", args)

			return runtime.None, errors.New("instrumented failure")
		}),
	}
}

func runSnapshotProgram(program *bytecode.Program) (result, runError string, calls []string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result, runError = "", fmt.Sprintf("panic: %v", recovered)
		}
	}()

	out, err := spec.Run(program, snapshotEnvironment(&calls)...)
	if err != nil {
		return "", err.Error(), calls
	}

	return string(out), "", calls
}

func snapshotConstant(value runtime.Value) string {
	switch v := value.(type) {
	case nil:
		return "nil"
	case runtime.Float:
		// The bit pattern separates -0 from 0 and one NaN from another.
		return "float:" + strconv.FormatUint(math.Float64bits(float64(v)), 16)
	default:
		return fmt.Sprintf("%T:%q", value, value.String())
	}
}

// canonicalProgram renders every field of a program that execution or tooling
// reads: instructions with their operands, constants by type and bits, catch
// ranges, parameters, function tables and metadata with source spans, debug
// points and the compiler version. Label addresses are kept. Label names are
// display text and are left out unless requested, because two labels at one
// address may be named in either order.
func canonicalProgram(program *bytecode.Program, labelNames bool) (string, error) {
	var out strings.Builder

	fmt.Fprintf(&out, "isa %d registers %d params %q\n", program.ISAVersion, program.Registers, program.Params)

	for pc, ins := range program.Bytecode {
		fmt.Fprintf(&out, "%d %d %s %d %d %d\n", pc, ins.Opcode, ins.Opcode,
			ins.Operands[0], ins.Operands[1], ins.Operands[2])
	}

	for i, value := range program.Constants {
		fmt.Fprintf(&out, "const %d %s\n", i, snapshotConstant(value))
	}

	for i, entry := range program.CatchTable {
		fmt.Fprintf(&out, "catch %d %d %d %d\n", i, entry[0], entry[1], entry[2])
	}

	functions, err := json.Marshal(program.Functions)
	if err != nil {
		return "", fmt.Errorf("functions: %w", err)
	}

	metadata := program.Metadata
	labels := metadata.Labels
	metadata.Labels = nil

	encoded, err := json.Marshal(metadata)
	if err != nil {
		return "", fmt.Errorf("metadata: %w", err)
	}

	fmt.Fprintf(&out, "functions %s\nmetadata %s\n", functions, encoded)

	for _, pc := range slices.Sorted(maps.Keys(labels)) {
		if labelNames {
			fmt.Fprintf(&out, "label %d %q\n", pc, labels[pc])
		} else {
			fmt.Fprintf(&out, "label %d\n", pc)
		}
	}

	return out.String(), nil
}

func snapshotDiagnosticsOf(err error) ([]snapshotDiagnostic, bool) {
	var (
		found []*diagnostics.Diagnostic
		set   *diagnostics.DiagnosticSet
		one   *diagnostics.Diagnostic
	)

	switch {
	case errors.As(err, &set):
		for _, d := range set.Errors() {
			found = append(found, d)
		}
	case errors.As(err, &one):
		found = append(found, one)
	default:
		return nil, false
	}

	out := make([]snapshotDiagnostic, len(found))

	for i, d := range found {
		item := snapshotDiagnostic{
			Kind:    string(d.Kind),
			Message: d.Message,
			Hint:    d.Hint,
			Note:    d.Note,
			Spans:   make([]snapshotSpan, len(d.Spans)),
		}

		if d.Cause != nil {
			item.Cause = d.Cause.Error()
		}

		for j, s := range d.Spans {
			item.Spans[j] = snapshotSpan{Label: s.Label, Start: s.Span.Start, End: s.Span.End, Main: s.Main}
		}

		out[i] = item
	}

	return out, true
}

func takeSnapshot(mode snapshotMode, c snapshotCase, options snapshotOptions) snapshotRecord {
	sum := sha256.Sum256([]byte(c.query))
	record := snapshotRecord{ID: c.id, Mode: mode.name, SourceSHA256: hex.EncodeToString(sum[:])}

	if options.programs {
		record.Source = c.query
	}

	program, err := mode.compiler.Compile(context.Background(), source.New(c.id, c.query))
	if err != nil {
		if found, ok := snapshotDiagnosticsOf(err); ok {
			record.Diagnostics = found
		} else {
			record.CompileError = err.Error()
		}

		return record
	}

	record.Accepted = true
	record.EffectiveLevel = program.Metadata.OptimizationLevel
	record.DebugPoints = len(program.Metadata.DebugPoints)

	if err := bytecode.ValidateProgram(program); err != nil {
		record.ValidationError = err.Error()
	}

	text, err := canonicalProgram(program, options.labelNames)
	if err != nil {
		record.ValidationError += " canonical form: " + err.Error()
	}

	sum = sha256.Sum256([]byte(text))
	record.ProgramSHA256 = hex.EncodeToString(sum[:])

	if options.programs {
		record.Program = text
	}

	if c.execute {
		record.Executed = true
		record.Result, record.RunError, record.Calls = runSnapshotProgram(program)
	}

	return record
}

// reviewSnapshotCases returns the parser diagnostics review corpus and,
// optionally, the prefixes and single deletions of its valid controls.
func reviewSnapshotCases(t testing.TB, edits bool) []snapshotCase {
	t.Helper()

	var review []struct{ ID, Q string }
	if err := json.Unmarshal(reviewCorpus, &review); err != nil {
		t.Fatal(err)
	}

	cases := []snapshotCase{
		{id: "playground/incomplete", query: playgroundObject},
		{id: "playground/closed", query: playgroundObject + "}"},
	}
	edited := map[string]bool{}

	for _, tc := range review {
		cases = append(cases, snapshotCase{id: "review/" + tc.ID, query: tc.Q})

		switch tc.ID {
		case "complex-ok", "minimal-ok", "loopctl", "callok", "templok", "nestedok":
			for i := 0; edits && i <= len(tc.Q); i++ {
				edited[tc.Q[:i]] = true

				if i < len(tc.Q) && !unicode.IsSpace(rune(tc.Q[i])) {
					edited[tc.Q[:i]+tc.Q[i+1:]] = true
				}
			}
		}
	}

	for i, q := range slices.Sorted(maps.Keys(edited)) {
		cases = append(cases, snapshotCase{id: fmt.Sprintf("review-edit/%03d", i), query: q})
	}

	return cases
}

func scalingSnapshotCases() []snapshotCase {
	var cases []snapshotCase

	for _, w := range compilerScalingWorkloads() {
		for _, n := range compilerScalingSmallSizes(w, nil) {
			cases = append(cases, snapshotCase{
				id:      fmt.Sprintf("scaling/%s/n=%d", w.name, n),
				query:   w.build(n),
				execute: !w.invalid,
			})
		}
	}

	return cases
}

// generatedSnapshotCases returns count generated queries, which must compile
// and run, and a damaged copy of each.
func generatedSnapshotCases(seed uint64, count int, joins, large bool) []snapshotCase {
	cases := make([]snapshotCase, 0, 2*count)

	for i := range count {
		s := seed + uint64(i)
		query, long := newSnapshotQueryGenerator(s, joins).program(large)
		variant := ""

		if joins {
			variant += "-joins"
		}

		if long {
			variant += "-long"
		}

		cases = append(cases,
			snapshotCase{id: fmt.Sprintf("generated%s/%d", variant, s), query: query, execute: true, mustRun: true},
			snapshotCase{id: fmt.Sprintf("malformed%s/%d", variant, s), query: (&snapshotRand{state: s}).malform(query)})
	}

	return cases
}

func externalSnapshotCases(t testing.TB, path string) []snapshotCase {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer file.Close()

	var cases []snapshotCase

	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 64<<20)

	for scanner.Scan() {
		var item struct {
			ID string `json:"id"`
			Q  string `json:"q"`
		}

		if err := json.Unmarshal(scanner.Bytes(), &item); err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		cases = append(cases, snapshotCase{id: "external/" + item.ID, query: item.Q})
	}

	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	return cases
}

func snapshotEnvInt(t testing.TB, name string, fallback, limit uint64) uint64 {
	t.Helper()

	text := os.Getenv(name)
	if text == "" {
		return fallback
	}

	value, err := strconv.ParseUint(text, 10, 64)
	if err != nil || value > limit {
		t.Fatalf("%s: %q is not a number up to %d", name, text, limit)
	}

	return value
}

// snapshotEnvFlag reports whether a variable holds its one accepted value. Any
// other text fails the test, so a misspelled switch is not taken for one that
// is off.
func snapshotEnvFlag(t testing.TB, name, on string) bool {
	t.Helper()

	text := os.Getenv(name)
	if text != "" && text != on {
		t.Fatalf("%s: %q is not %q", name, text, on)
	}

	return text == on
}

func snapshotConfigFromEnv(t testing.TB) snapshotConfig {
	t.Helper()

	config := snapshotConfig{
		out:     os.Getenv(snapshotOutEnv),
		queries: os.Getenv(snapshotQueriesEnv),
		seed:    snapshotEnvInt(t, snapshotSeedEnv, snapshotDefaultSeed, math.MaxUint64),
		count:   int(snapshotEnvInt(t, snapshotCountEnv, snapshotDefaultCount, snapshotMaxCount)),
		joins:   snapshotEnvFlag(t, snapshotJoinsEnv, "1"),
		options: snapshotOptions{
			labelNames: snapshotEnvFlag(t, snapshotLabelsEnv, "names"),
			programs:   snapshotEnvFlag(t, snapshotProgramsEnv, "1"),
		},
	}

	// Label names differ between two compilations of one source, which the
	// check of a corpus against itself would report.
	if config.out == "" && (config.options.labelNames || config.options.programs) {
		t.Fatalf("%s and %s need %s", snapshotLabelsEnv, snapshotProgramsEnv, snapshotOutEnv)
	}

	return config
}

// checkSnapshot verifies one record on its own: the effective configuration,
// bytecode validity, that a run did not panic, that a query which must run
// did and, when repeat is set, that a second compilation and run produce the
// same record.
func checkSnapshot(mode snapshotMode, c snapshotCase, record snapshotRecord, options snapshotOptions, repeat bool) string {
	switch {
	case record.CompileError != "":
		return "compilation failed without a diagnostic: " + record.CompileError
	case !record.Accepted && len(record.Diagnostics) == 0:
		return "rejected without a diagnostic"
	case !record.Accepted && c.mustRun:
		return fmt.Sprintf("rejected: %+v", record.Diagnostics)
	case !record.Accepted:
		for _, d := range record.Diagnostics {
			for _, s := range d.Spans {
				if s.Start < 0 || s.End < s.Start || s.End > len(c.query) {
					return fmt.Sprintf("diagnostic span [%d, %d) outside the %d byte source", s.Start, s.End, len(c.query))
				}
			}
		}
	case record.ValidationError != "":
		return "invalid bytecode: " + record.ValidationError
	case record.EffectiveLevel != int(mode.level):
		return fmt.Sprintf("effective optimization level %d, want %d", record.EffectiveLevel, int(mode.level))
	case !mode.debug && record.DebugPoints > 0:
		return fmt.Sprintf("%d debug points without debug information", record.DebugPoints)
	case mode.debug && c.execute && record.DebugPoints == 0:
		// A source without an executable statement has no debug point; every
		// query that is run has one.
		return "no debug point with debug information"
	case strings.HasPrefix(record.RunError, "panic:"):
		return "the run panicked: " + record.RunError
	case c.mustRun && record.RunError != "":
		return "the run failed: " + record.RunError
	}

	if !repeat {
		return ""
	}

	if again := takeSnapshot(mode, c, options); !reflect.DeepEqual(record, again) {
		return fmt.Sprintf("a second compilation differs:\n%+v\n%+v", record, again)
	}

	return ""
}

// compareSnapshotModes reports an observable difference between two modes.
// Programs and error texts legitimately differ between levels; acceptance,
// diagnostics, results and host calls must not.
func compareSnapshotModes(a, b snapshotRecord) string {
	switch {
	case a.Accepted != b.Accepted:
		return fmt.Sprintf("accepted %t and %t", a.Accepted, b.Accepted)
	case !reflect.DeepEqual(a.Diagnostics, b.Diagnostics):
		return fmt.Sprintf("diagnostics %+v and %+v", a.Diagnostics, b.Diagnostics)
	case a.Result != b.Result:
		return fmt.Sprintf("results %s and %s", a.Result, b.Result)
	case (a.RunError == "") != (b.RunError == ""):
		return fmt.Sprintf("run errors %q and %q", a.RunError, b.RunError)
	case !slices.Equal(a.Calls, b.Calls):
		return fmt.Sprintf("host calls\n%s\nand\n%s", strings.Join(a.Calls, "\n"), strings.Join(b.Calls, "\n"))
	}

	return ""
}
