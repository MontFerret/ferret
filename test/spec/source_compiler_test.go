package spec

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
)

func TestMislabeledCompilerControls(t *testing.T) {
	const selector = "FERRET_TEST_MISLABELED_COMPILER"
	if mode := os.Getenv(selector); mode != "" {
		fmt.Printf("child GOMAXPROCS=%d\n", runtime.GOMAXPROCS(0))
		options := []compiler.Option{compiler.WithOptimizationLevel(compiler.Full)}
		level := compiler.Basic
		if mode == "debug" {
			options = append(options, compiler.WithDebugInfo())
			level = compiler.None
		}
		c := &SourceCompiler{compiler: mustNewCompiler(options...), level: level}
		runner := Runner{Name: "VM/source/" + level.String(), Source: c}
		fixture := func(t *testing.T) (Fixture, error) {
			t.Fatal("fixture unexpectedly built")
			return Fixture{}, nil
		}
		runner.Run(t, []Spec{NewSpec("RETURN 7", "mislabeled").Expect().ExecNative(int64(7)).WithFixture(fixture)})
		return
	}

	for _, tc := range []struct {
		name    string
		level   string
		failure string
	}{
		{"optimization", "basic", "requested optimization basic, effective optimization full"},
		{"debug", "none", "effective debug configuration: expected ordinary source without debug points"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cpus := runtime.GOMAXPROCS(0)
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMislabeledCompilerControls$", "-test.v", fmt.Sprintf("-test.cpu=%d", cpus))
			cmd.Env = append(os.Environ(), selector+"="+tc.name)
			data, err := cmd.CombinedOutput()
			log := string(data)
			cpuReport := fmt.Sprintf("child GOMAXPROCS=%d", cpus)
			if !strings.Contains(log, "\n"+cpuReport+"\n") {
				t.Fatalf("missing child report %q\n%s", cpuReport, log)
			}
			t.Log(cpuReport)
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Fatalf("child result = %v, want process failure\n%s", err, log)
			}
			leaf := "TestMislabeledCompilerControls/VM/source/" + tc.level + "/mislabeled"
			if !strings.Contains(log, "--- FAIL: "+leaf+" (") || !strings.Contains(log, tc.failure) || strings.Contains(log, "fixture unexpectedly built") {
				t.Fatalf("configuration mismatch was not rejected before execution\n%s", log)
			}
		})
	}
}
