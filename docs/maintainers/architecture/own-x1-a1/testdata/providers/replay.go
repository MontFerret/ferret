//go:build ignore

// Run from the research bundle. All edits, including Go module selection,
// occur in a new directory. The Git source and the generated VM trees are inputs.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	pin    = "cc618dbf9eadf7afb92bfeee35d382f75c923342"
	sqlite = "github.com/MontFerret/contrib/modules/db/sqlite"
	html   = "github.com/MontFerret/contrib/modules/web/html"
	ferret = "github.com/MontFerret/ferret/v2"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func copyFile(src, dst string) {
	data, err := os.ReadFile(src)
	check(err)
	check(os.WriteFile(dst, data, 0644))
}

func main() {
	if len(os.Args) != 4 {
		panic("usage: go run testdata/providers/replay.go TREE_ROOT CONTRIB_REPO NEW_OUTPUT")
	}
	check(os.Setenv("GOWORK", "off"))
	trees, err := filepath.Abs(os.Args[1])
	check(err)
	out, err := filepath.Abs(os.Args[3])
	check(err)
	check(os.Mkdir(out, 0755))
	logs := filepath.Join(out, "logs")
	check(os.Mkdir(logs, 0755))
	archive := exec.Command("git", "-C", os.Args[2], "archive", pin, "modules/db/sqlite", "modules/web/html")
	tar := exec.Command("tar", "-xf", "-", "-C", out)
	tar.Stdin, err = archive.StdoutPipe()
	check(err)
	check(archive.Start())
	check(tar.Run())
	check(archive.Wait())

	run := func(dir, name string, args ...string) {
		fmt.Println(name, args)
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		data, err := cmd.CombinedOutput()
		if name != "" {
			check(os.WriteFile(filepath.Join(logs, name+".txt"), data, 0644))
		}
		if name == "unadapted" && err != nil && bytes.Contains(data, []byte("FunctionConstraint")) && bytes.Contains(data, []byte(sqlite+"/lib")) && bytes.Contains(data, []byte(html+"/lib")) {
			return
		}
		if err != nil || name == "unadapted" {
			fmt.Fprint(os.Stderr, string(data))
			panic(fmt.Sprintf("unexpected result for %s: %v", name, err))
		}
	}
	db := filepath.Join(out, "modules/db/sqlite")
	web := filepath.Join(out, "modules/web/html")
	run(db, "control-sqlite", "go", "test", "-mod=readonly", "-count=1", "-v", "./core", ".", "-run", "^Test(PrivateMemoryDatabasesAreIsolated|SharedURIMemoryDatabase|MemoryOnlyModuleAllowsMemoryDB|Transaction.*)$")
	run(web, "control-html", "go", "test", "-mod=readonly", "-count=1", "-v", "./drivers/cdp/dom", "./drivers/memory", "-run", "^Test(HTMLDocumentStateReplacement|DetachedDocumentRetainsMetadata|ElementExecutor|DocumentRefresh|CSSXResultNormalization|HTMLElementRemoveAt)")
	for _, mode := range []string{"feature", "main", "A", "B", "C"} {
		dir := filepath.Join(out, mode)
		check(os.Mkdir(dir, 0755))
		copyFile(db+"/go.mod", dir+"/go.mod")
		for _, src := range []string{db, web} {
			sums, err := os.ReadFile(src + "/go.sum")
			check(err)
			f, err := os.OpenFile(dir+"/go.sum", os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0644)
			check(err)
			_, err = f.Write(sums)
			check(err)
			check(f.Close())
		}
		run(dir, "", "go", "mod", "edit", "-module=example.com/own-x1/providers", "-require="+html+"@v0.0.0", "-require="+sqlite+"@v0.0.0", "-replace="+html+"=../modules/web/html", "-replace="+sqlite+"=../modules/db/sqlite", "-replace="+ferret+"="+filepath.Join(trees, mode))
		files, err := filepath.Glob("testdata/providers/*_test.go")
		check(err)
		if len(files) == 0 {
			panic("run from the OWN.X1-A.1 bundle")
		}
		for _, src := range files {
			copyFile(src, filepath.Join(dir, filepath.Base(src)))
		}
		adapter := "candidate"
		if mode == "main" || mode == "feature" {
			adapter = "stock"
		}
		copyFile("testdata/providers/"+adapter+".txt", dir+"/mode_test.go")

		const suite = "^(TestSQLite.*|TestHTTP|TestCDPFQL)$"
		run(dir, "", "go", "test", "-mod=mod", "-c", "-o", "normal.test", ".")
		if mode == "feature" {
			run(dir, "unadapted", "go", "build", "-mod=mod", sqlite, html)
			run(dir, "live-control", "./normal.test", "-test.v", "-test.timeout=90s", "-test.run=^TestProviderCDP$")
		}
		run(dir, mode, "./normal.test", "-test.v", "-test.timeout=90s", "-test.run="+suite)
		run(dir, "", "go", "test", "-mod=readonly", "-race", "-c", "-o", "race.test", ".")
		run(dir, mode+"-race", "./race.test", "-test.v", "-test.timeout=180s", "-test.count=2", "-test.run="+suite)
	}
}
