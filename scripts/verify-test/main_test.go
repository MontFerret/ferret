package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyTestReportsGoResults(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	module := filepath.Join(t.TempDir(), "fixture with spaces")
	if err := os.Mkdir(module, 0o755); err != nil {
		t.Fatal(err)
	}

	writeFixture(t, module, "go.mod", "module example.com/verify-fixture\n\ngo 1.26.0\n")
	writeFixture(t, module, "fixture_test.go", `package fixture
import (
	"runtime"
	"testing"
)

func TestGroup(t *testing.T) {
	t.Run("literal.[name]", func(t *testing.T) { t.Log("passing fixture ran") })
	t.Run("alternative", func(t *testing.T) { t.Skip("fixture unavailable") })
}

func TestAllSkipped(t *testing.T) {
	t.Run("skip", func(t *testing.T) { t.Skip("fixture unavailable") })
}

func TestParentSkips(t *testing.T) {
	t.Run("child", func(t *testing.T) {})
	t.Skip("parent fixture unavailable")
}

func TestSlashName(t *testing.T) {
	t.Run("group/child", func(t *testing.T) {})
	t.Run("group//child", func(t *testing.T) {})
}

func TestCPU(t *testing.T) {
	if runtime.GOMAXPROCS(0) != 1 {
		t.Skip("fixture expects one processor")
	}
}

func TestFailure(t *testing.T) { t.Fatal("deliberate test failure") }
`)
	broken := filepath.Join(module, "broken")
	if err := os.Mkdir(broken, 0o755); err != nil {
		t.Fatal(err)
	}

	writeFixture(t, broken, "fixture.go", "package broken\nvar _ = deliberateBuildFailure\n")
	for _, tc := range []struct {
		name, pkg, selection string
		output               []string
		code                 int
	}{
		{"parent", ".", "TestGroup", []string{"=== RUN   TestGroup/literal.[name]", "passing fixture ran", "selected cases 1 passed, 1 skipped"}, 0},
		{"exact child", ".", "TestGroup/literal.[name]", []string{"--- PASS: TestGroup/literal.[name]", "selected cases 1 passed, 0 skipped"}, 0},
		{"missing child", ".", "TestGroup/missing", []string{"--- PASS: TestGroup", "verification empty"}, 1},
		{"missing test", ".", "TestMissing", []string{"verification empty"}, 1},
		{"all skipped", ".", "TestAllSkipped", []string{"fixture unavailable", "verification skipped: all 1"}, 1},
		{"selected parent skips", ".", "TestParentSkips", []string{"--- PASS: TestParentSkips/child", "verification skipped: all 1"}, 1},
		{"virtual parent", ".", "TestSlashName/group", []string{"--- PASS: TestSlashName/group/child", "verification empty"}, 1},
		{"empty name component", ".", "TestSlashName/group//child", []string{"--- PASS: TestSlashName/group//child", "selected cases 1 passed, 0 skipped"}, 0},
		{"test fails", ".", "TestFailure", []string{"deliberate test failure", "named test failed", "go test exited 1"}, 1},
		{"build fails", "./broken", "TestMissing", []string{"undefined: deliberateBuildFailure", "Go build failed", "go test exited 1"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := verifyTest(module, tc.pkg, tc.selection, &stdout, &stderr)
			log := stdout.String() + stderr.String()
			if code != tc.code {
				t.Fatalf("exit = %d, want %d\n%s", code, tc.code, log)
			}

			for _, want := range tc.output {
				if !strings.Contains(log, want) {
					t.Errorf("output missing %q:\n%s", want, log)
				}
			}
		})
	}

	t.Run("GOFLAGS CPU matrix", func(t *testing.T) {
		t.Setenv("GOFLAGS", "-cpu=1,2")
		t.Setenv("GOMAXPROCS", "1")

		var stdout, stderr bytes.Buffer
		code := verifyTest(module, ".", "TestCPU", &stdout, &stderr)
		if code != 0 || strings.Count(stdout.String(), "=== RUN   TestCPU") != 1 {
			t.Fatalf("expected the fixture to pass once with exit 0, got exit %d\n%s%s", code, stdout.String(), stderr.String())
		}
	})
}

func TestVerifyTestReportsMissingGo(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	var stdout, stderr bytes.Buffer
	if code := verifyTest(".", ".", "TestMissing", &stdout, &stderr); code == 0 {
		t.Fatalf("missing Go succeeded:\n%s", stdout.String())
	}

	if !strings.Contains(stderr.String(), "verification blocked: could not start go test") {
		t.Fatalf("missing Go diagnostic:\n%s", stderr.String())
	}
}

func TestMakeVerifyFastPreservesLiteralArguments(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("MAKEFLAGS", "")
	makeExecutable := findGNUMake(t)
	module := filepath.Join(t.TempDir(), "module with$dollar")
	if err := os.Mkdir(module, 0o755); err != nil {
		t.Fatal(err)
	}

	writeFixture(t, module, "go.mod", "module example.com/verify-make-fixture\n\ngo 1.26.0\n")
	writeFixture(t, module, "fixture_test.go", `package fixture
import "testing"

func TestName(t *testing.T) {
	t.Run("with$dollar", func(t *testing.T) { t.Log("literal dollar test ran") })
	t.Run("withollar", func(t *testing.T) { t.Log("wrong sibling ran") })
}
`)
	cmd := exec.CommandContext(t.Context(), makeExecutable, "verify-fast",
		"VERIFY_MODULE="+module, "VERIFY_PACKAGE=.", "VERIFY_TEST=TestName/with$dollar")
	cmd.Dir = filepath.Join("..", "..")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make verify-fast: %v\n%s", err, output)
	}

	log := string(output)
	if !strings.Contains(log, "literal dollar test ran") || strings.Contains(log, "wrong sibling ran") {
		t.Fatalf("expected only the selected dollar-named subtest to run:\n%s", log)
	}
}

func findGNUMake(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"make", "gmake"} {
		path, err := exec.LookPath(name)
		if errors.Is(err, exec.ErrNotFound) {
			continue
		}

		if err != nil {
			t.Fatal(err)
		}

		output, err := exec.CommandContext(t.Context(), path, "--version").Output()
		if err == nil && bytes.HasPrefix(output, []byte("GNU Make ")) {
			return path
		}
	}

	t.Skip("GNU Make is unavailable")

	return ""
}

func writeFixture(t *testing.T, dir, name, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
