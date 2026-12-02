package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "Usage: verify-test <module directory> <package pattern> <TestName[/Subtest]>")
		os.Exit(1)
	}

	os.Exit(verifyTest(os.Args[1], os.Args[2], os.Args[3], os.Stdout, os.Stderr))
}

func verifyTest(module, pkg, selection string, stdout, stderr io.Writer) int {
	if module == "" || pkg == "" || strings.HasPrefix(pkg, "-") {
		fmt.Fprintln(stderr, "Focused verification blocked: supply a module directory and one Go package pattern.")

		return 1
	}

	if !strings.HasPrefix(selection, "Test") {
		fmt.Fprintln(stderr, "Focused verification blocked: supply a Go test name such as TestName or TestName/Subtest.")

		return 1
	}

	parts := strings.Split(selection, "/")
	for i, part := range parts {
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}

	pattern := strings.Join(parts, "/")
	fmt.Fprintf(stdout, "Focused verification: module %q, package %q, test %q (fresh)\n", module, pkg, selection)
	cmd := exec.Command("go", "-C", module, "test", "-json", "-count=1", "-cpu=", "-run="+pattern, pkg)
	cmd.Stderr = stderr
	output, err := cmd.StdoutPipe()
	if err != nil {
		fmt.Fprintf(stderr, "Focused verification blocked: %v\n", err)

		return 1
	}

	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stderr, "Focused verification blocked: could not start go test: %v\n", err)

		return 1
	}

	evidence := newTestEvidence(selection)
	readErr := evidence.read(output, stdout)
	if err := cmd.Wait(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() > 0 {
			fmt.Fprintf(stderr, "Focused verification failed (%s): go test exited %d.\n", evidence.failure(), exit.ExitCode())

			return exit.ExitCode()
		}

		fmt.Fprintf(stderr, "Focused verification failed: %v\n", err)

		return 1
	}

	if readErr != nil {
		fmt.Fprintf(stderr, "Focused verification failed: could not read Go test evidence: %v\n", readErr)

		return 1
	}

	passed, skipped, complete := evidence.leaves()
	switch {
	case !complete:
		fmt.Fprintln(stderr, "Focused verification failed: incomplete or unsuccessful named test evidence.")
	case passed > 0:
		fmt.Fprintf(stdout, "Focused verification passed: selected cases %d passed, %d skipped.\n", passed, skipped)

		return 0
	case skipped > 0:
		fmt.Fprintf(stderr, "Focused verification skipped: all %d selected test cases skipped.\n", skipped)
	default:
		fmt.Fprintln(stderr, "Focused verification empty: no selected named test or subtest ran.")
	}

	return 1
}
