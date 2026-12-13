// Run from the bundle directory. Prepare disposable modules against two immutable trees.
package main

import (
	"archive/tar"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	alpha    = "e48730424a7c1466c81b4fb34c826180b9c65be3"
	baseline = "e11ab2346763e0e873b0bea35af2b45122571aee"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func run(dir, name string, args ...string) string {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	b, err := cmd.Output()
	must(err)

	return strings.TrimSpace(string(b))
}

func export(repo, rev, path string) {
	// Only module inputs are needed. Avoid extracting git metadata and links.
	data, err := exec.Command("git", "-C", repo, "archive", rev, "go.mod", "go.sum", "pkg").Output()
	must(err)
	r := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}

		must(err)
		if h.Typeflag != tar.TypeReg {
			continue
		}

		if !filepath.IsLocal(h.Name) {
			panic(h.Name)
		}

		file := filepath.Join(path, h.Name)
		must(os.MkdirAll(filepath.Dir(file), 0755))
		b, err := io.ReadAll(r)
		must(err)
		must(os.WriteFile(file, b, 0644))
	}
}

func main() {
	repo := flag.String("repo", "../../../..", "Ferret checkout with all frozen objects")
	work := flag.String("work", "", "empty scratch directory")
	flag.Parse()
	if *work == "" {
		panic("supply -work")
	}

	dir, err := filepath.Abs(*work)
	must(err)
	for _, rev := range []string{alpha, baseline,
		"6c656a22056df37da4103596ba31510b4801c0f6", "dbd33875a8588b5f17cf185a7295cb94066c4168",
		"6d933b9d9e317ec254e50341006ac656678b4f6b", "a85c9530e2868ebe4bdf988d6c270102ad9e3a83",
		"a2a0860cea0aec1d92f0e7b704aba87663e0bdd6", "281c49c996467968961f163693d415c55792fe04",
		"7c55ff6e88a837d1c81d235ecfb587c65c23dd71"} {
		fmt.Println(run(*repo, "git", "show", "-s", "--format=%H %s", rev))
	}

	for _, pkg := range []string{"runtime", "sdk", "encoding", "stdlib", "vm/call_host.go", "vm/result.go"} {
		a := run(*repo, "git", "rev-parse", alpha+":pkg/"+pkg)
		if a != run(*repo, "git", "rev-parse", baseline+":pkg/"+pkg) {
			panic(pkg)
		}

		fmt.Println(pkg, a)
	}

	must(os.Setenv("GOWORK", "off"))
	for _, rev := range []string{baseline, alpha} {
		root := filepath.Join(dir, rev[:8])
		must(os.Mkdir(root, 0755))
		ferret := filepath.Join(root, "ferret")
		export(*repo, rev, ferret)
		for _, name := range []string{"lab", "external"} {
			dst := filepath.Join(root, name)
			must(os.CopyFS(dst, os.DirFS(name)))
			run(dst, "go", "mod", "edit", "-replace=github.com/MontFerret/ferret/v2="+ferret)
			run(dst, "go", "list", "-mod=mod", "-deps", "-test", "./...")
		}
	}
}
