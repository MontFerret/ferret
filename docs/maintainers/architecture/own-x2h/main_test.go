package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCloneKeepsInheritedFiles(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "copy")
	write(filepath.Join(src, "pkg/fixture_test.go"), "unchanged\n")
	must(os.Chmod(filepath.Join(src, "pkg/fixture_test.go"), 0755))
	before := digest(src)
	write(filepath.Join(src, "pkg/x2fbench/audit_test.go"), "stale\n")
	clone(src, dst)

	if digest(dst) != before || digest(src) != before {
		t.Fatal("unexpected source drift")
	}

	info, err := os.Stat(filepath.Join(dst, "pkg/fixture_test.go"))
	if err != nil || info.Mode().Perm() != 0755 {
		t.Fatal("executable mode lost")
	}

	if _, err := os.Stat(filepath.Join(dst, "pkg/x2fbench")); !os.IsNotExist(err) {
		t.Fatal("stale fixtures copied")
	}

	write(filepath.Join(dst, "pkg/fixture_test.go"), "changed\n")
	if digest(src) != before || digest(dst) == before {
		t.Fatal("copy is not isolated or digest missed test changes")
	}
}

func TestRejectUnexpectedAnchor(t *testing.T) {
	for _, src := range []string{"package p\n", "package p\n// old old\n"} {
		t.Run(src, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "input.go")
			write(file, src)

			defer func() {
				if recover() == nil || read(file) != src {
					t.Error("accepted a missing or repeated anchor")
				}
			}()

			edit(file, "old", "new")
		})
	}
}
