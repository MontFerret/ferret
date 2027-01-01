package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const fixtures = "x2f-src/docs/maintainers/architecture/own-x2f/bench/testdata"

func build(work, dir, id string) {
	switch id {
	case "B0", "G", "NG", "C", "NC":
	default:
		panic("unknown export " + id)
	}

	// Match the fixture source byte-for-byte between G and the trial.
	family := id
	if id == "C" {
		family = "G"
	} else if id == "NC" {
		family = "NG"
	}

	original := []string{"common"}
	added := []string{"app", "source", "inputs", "query", "memory"}
	if family != "B0" {
		original = append(original, "ordinary", "x2f")
	}

	if family == "G" {
		original = append(original, "private", "candidate")
		added = append(added, "owned", "errors")
	} else {
		added = append(added, "plain")
	}

	for _, audit := range []bool{true, false} {
		tier := "timed"
		if audit {
			tier = "audit"
		}

		fmt.Println("build", id, tier)
		root := filepath.Join(dir, id+"-"+tier)
		must(os.Mkdir(root, 0755))
		must(os.CopyFS(root, os.DirFS(filepath.Join(work, id))))
		b := filepath.Join(root, "pkg/x2fbench")
		must(os.Mkdir(b, 0755))
		must(os.Mkdir(filepath.Join(b, "corpus"), 0755))
		install(b, "internal/corpus/rows.go", "corpus/rows.go")
		for _, file := range original {
			name := file + "_test.go"
			install(b, filepath.Join(work, fixtures, name), name)
		}

		for _, file := range added {
			name := file + "_test.go"
			install(b, filepath.Join("testdata", name), name)
		}

		if audit && family != "B0" {
			instrument(root)
			install(b, "testdata/work_test.go", "work_test.go")
		} else {
			install(b, "testdata/nowork_test.go", "work_test.go")
		}

		conf := fmt.Sprintf("package measure\n\nconst audit = %t\nconst buildArm = %q\n", audit, family)
		save(filepath.Join(b, "config_test.go"), []byte(conf))
		bin := filepath.Join(dir, id+"-"+tier+".test")
		invoke(root, "go", "test", "-c", "-trimpath", "-o", bin, "./pkg/x2fbench")
		hash := digest(bin)
		fmt.Println("binary", id, tier, hash)
		save(bin+".sha256", []byte(hash))

		if !audit {
			// No time preflight. In particular, no candidate clocks on holdouts.
			continue
		}

		out := invoke(root, bin, "-test.run=^TestAppAudit$", "-test.v", "-test.timeout=120s", "-test.count=1")
		for _, row := range applications(id, true) {
			name := strings.TrimPrefix(row, "App/")
			if strings.Count(out, "--- PASS: TestAppAudit/"+name+" (") != 1 {
				panic("missing application audit " + name)
			}
		}

		if id != "B0" {
			// X2f's checks live inside its benchmark functions. This binary
			// includes counters, and none of its clocks are observations.
			rows := guardrails(id)
			log := invoke(root, bin, append(options("2x", selector(rows)), "-test.v")...)
			for _, row := range rows {
				if strings.Count(log, "Benchmark"+row+"-2") != 1 {
					panic("missing inherited audit " + row)
				}
			}
		}
	}
}

func install(dir, from, name string) {
	data := read(from)
	fmt.Printf("fixture %s %x\n", name, sha256.Sum256(data))
	save(filepath.Join(dir, name), data)
}

func binary(dir, id string) string {
	name := filepath.Join(dir, base(id)+"-timed.test")
	if digest(name) != string(read(name+".sha256")) {
		panic("binary drift " + id)
	}

	return name
}

func invoke(dir, name string, args ...string) string {
	fmt.Println("exec", filepath.Base(name), strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &out)
	cmd.Stderr = cmd.Stdout
	must(cmd.Run())

	return out.String()
}

func digest(name string) string {
	return fmt.Sprintf("%x", sha256.Sum256(read(name)))
}

func read(name string) []byte {
	data, err := os.ReadFile(name)
	must(err)

	return data
}

func save(name string, data []byte) {
	must(os.WriteFile(name, data, 0644))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
