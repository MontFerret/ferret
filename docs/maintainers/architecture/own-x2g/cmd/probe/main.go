// Command probe adapts X2f's separate, untimed audit to the two new stages.
// The instrumented tree is never an input to the timing build.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	if len(os.Args) != 3 || (os.Args[2] != "G" && os.Args[2] != "R") {
		panic("usage: go run ./cmd/probe X2F_DIR R|G")
	}

	x, err := filepath.Abs(os.Args[1])
	must(err)
	work := filepath.Join(x, "../../../../../view-"+os.Args[2])
	data, err := os.ReadFile(filepath.Join(x, "cmd/probe/main.go"))
	must(err)

	s := string(data)
	replace := func(old, new string) {
		if strings.Count(s, old) != 1 {
			panic(fmt.Sprintf("expected one occurrence of %q", old))
		}

		s = strings.Replace(s, old, new, 1)
	}

	replace("EmptyEndCAS,Lock", "EmptyEndCAS,StopCAS,DetachCAS,Lock")
	replace(`"b := new(account)",`, `"if s.state.CompareAndSwap(idle, emptyStopped)", "Work.StopCAS++;if s.state.CompareAndSwap(idle, emptyStopped)",
 "if r.state.CompareAndSwap(state, ended)", "Work.DetachCAS++;if r.state.CompareAndSwap(state, ended)",
 "b := new(account)",`)
	replace("w.Lock!=2", "w.Lock!=0||w.StopCAS!=1||w.DetachCAS!=1")

	if os.Args[2] == "G" {
		replace(`"s := &Boundary{parent:", "Work.Begin++;s := &Boundary{parent:"`, `"run := &execution{", "Work.Begin++;run := &execution{"`)
		replace("record{},node{},account{}", "execution{},rootFields{},record{},node{},account{}")
	}

	path := filepath.Join(work, "probe.go")
	must(os.WriteFile(path, []byte(s), 0644))
	cmd := exec.Command("go", "run", path, work)
	cmd.Dir = x
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	must(cmd.Run())
}
