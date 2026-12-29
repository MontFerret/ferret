// Command ownx2g derives disposable stages from a verified X2f export.
package main

import (
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	boundary = "/pkg/internal/lifetime/boundary.go"
	acquire  = "/pkg/internal/lifetime/acquire.go"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func edit(path string, pairs ...string) {
	data, err := os.ReadFile(path)
	must(err)

	s := string(data)
	for i := 0; i < len(pairs); i += 2 {
		if strings.Count(s, pairs[i]) != 1 {
			panic(fmt.Sprintf("%s: expected one occurrence of %q", path, pairs[i]))
		}

		s = strings.Replace(s, pairs[i], pairs[i+1], 1)
	}

	data, err = format.Source([]byte(s))
	must(err)
	must(os.WriteFile(path, data, 0644))
}

func main() {
	if len(os.Args) != 3 {
		panic("usage: go run . WORK R|G|M-G|N-X|N-G")
	}

	w, id := os.Args[1], os.Args[2]
	src := "X"
	switch id {
	case "R", "G", "N-X":
	case "M-G":
		src = "M"
	case "N-G":
		src = "G"
	default:
		panic("unknown export")
	}

	dest := filepath.Join(w, id)
	must(os.Mkdir(dest, 0755))
	must(exec.Command("cp", "-a", filepath.Join(w, src)+"/.", dest).Run())

	if strings.HasPrefix(id, "N-") {
		edit(dest+boundary, "const Automatic = true", "const Automatic = false")

		return
	}

	fixed(dest)

	if id != "R" {
		compact(dest)
	}

	if id != "M-G" {
		must(os.CopyFS(dest, os.DirFS("testdata/overlay")))
	}
}

func fixed(dir string) {
	edit(dir+boundary,
		"active\n\tstopped\n\tclosing", "active\n stopped\n emptyStopped // sealed before first activation\n closing",
		"s.n = &p.book.root", `s.n = &p.book.root
  s.state.Store(active) // Even an empty resumed book requires locked handoff.`,
		"func (s *Boundary) Stop() {", `func (s *Boundary) Stop() {
  if s.state.CompareAndSwap(idle, emptyStopped) {
   return
  }
`,
		"func (r *Boundary) Detach() (Policy, error) {", `func (r *Boundary) Detach() (Policy, error) {
  // Never inspect the ledger without the lock. Only a never-activated
  // root can transition directly to ended. Retry if Stop sealed it.
  for {
   state := r.state.Load()
   if state != idle && state != emptyStopped {
    break
   }

   if r.state.CompareAndSwap(state, ended) {
    return Policy{Limit: r.limit}, nil
   }
  }
`)
	edit(dir+acquire,
		"b := q.r.ledger()", `// The first reservation competes with an empty Stop or Detach.
  // Once active, the mutex covers admission through pending publication
  // or transfer. Refusal never restores idle.
  if q.r.state.Load() != active && !q.r.state.CompareAndSwap(idle, active) {
   return nil, ErrExpired
  }

  b := q.r.ledger()`)
}
