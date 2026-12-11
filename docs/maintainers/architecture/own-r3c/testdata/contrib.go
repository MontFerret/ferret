// Overlay tests into the pinned downstream module without replacing its Ferret.
package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		panic("contrib.go CONTRIB OUT")
	}

	root, err := filepath.Abs(os.Args[1])
	if err != nil {
		panic(err)
	}

	git := exec.Command("git", "-C", root, "rev-parse", "HEAD")

	sha, err := git.Output()
	if err != nil || strings.TrimSpace(string(sha)) != "cc618dbf9eadf7afb92bfeee35d382f75c923342" {
		panic("unexpected contrib revision")
	}

	if err = exec.Command("git", "-C", root, "diff", "--quiet", "HEAD", "--", "modules/web/html").Run(); err != nil {
		panic(err)
	}

	bindings := map[string]string{}
	for name, pkg := range map[string]string{"memory": "memory", "cdp": "cdp/eval", "dom": "cdp/dom", "transport": "cdp/dom"} {
		src, err := filepath.Abs("testdata/" + name + ".txt")
		if err != nil {
			panic(err)
		}

		bindings[filepath.Join(root, "modules/web/html/drivers", pkg, "own_r3c_"+name+"_test.go")] = src
	}

	data, err := json.Marshal(map[string]any{"Replace": bindings})
	if err != nil {
		panic(err)
	}

	if err = os.WriteFile(filepath.Join(os.Args[2], "contrib.json"), data, 0644); err != nil {
		panic(err)
	}
}
