package main

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const bundle = "docs/maintainers/architecture/resource-ownership-2.7i.3b"

type (
	campaign struct {
		root, work, out string
	}
	revision struct {
		name, sha string
	}
	selection struct {
		pkg, filter string
	}
)

var historical = []revision{
	{"original", "7ddea06439c4110e5ae54be0cfb09849d267fc7b"},
	{"reviewed", "df49fce16dcdfd45afd7f8bfcbf4e55b0fc83a50"},
	{"task1", "642641305debc094b97e37fae2fa196cbd347262"},
	{"batched", "8a328d479cdc6884420767fca009d9ba7d6b99c0"},
}

var primary = []selection{
	{"vm", "^BenchmarkCancellationSafepoint$/^(StraightLine|HostCallSequence|IteratorLoop)$/^Background$"},
	{"vm", "^Benchmark(CallContext(HostLoop|BorrowedHostLoop)|DetachedResultCleanup)$"},
	{"vm", "^BenchmarkPoolAcquireRelease$/^(Reuse|Dispose)$"},
	{"engine", "^BenchmarkSessionRun$"},
	{"materialization", "^BenchmarkProductionMaterialization$/^json$/^scalar$"},
}

func (c *campaign) run(phase string) error {
	for _, p := range []string{c.work, c.out} {
		if err := os.MkdirAll(p, 0755); err != nil {
			return err
		}
	}
	// Go resolves the working directory physically on macOS. Overlay keys must
	// use that same spelling, rather than the /var -> /private/var alias.
	var err error
	c.work, err = filepath.EvalSymlinks(c.work)
	if err != nil {
		return err
	}
	c.out, err = filepath.EvalSymlinks(c.out)
	if err != nil {
		return err
	}
	steps := []struct {
		run  func() error
		name string
	}{
		{name: "prepare", run: c.prepare}, {name: "smoke", run: c.smoke}, {name: "historical", run: c.history}, {name: "prototypes", run: c.prototypes}, {name: "defer-ablation", run: c.deferAblation}, {name: "mixed", run: c.mixedWorkload},
		{name: "components", run: c.components}, {name: "retention", run: c.retention}, {name: "gc", run: c.gcCost}, {name: "profiles", run: c.profiles}, {name: "cold-profiles", run: c.coldProfiles},
		{name: "verify", run: c.verify}, {name: "corpus", run: c.corpus}, {name: "trace", run: c.trace}, {name: "sources", run: c.sources}, {name: "manifest", run: c.recordFixtures}, {name: "analysis", run: c.analysis},
	}
	for _, step := range steps {
		if phase == step.name || phase == "all" {
			fmt.Println("starting", step.name)
			if err := step.run(); err != nil {
				return fmt.Errorf("%s: %w", step.name, err)
			}
			fmt.Println("completed", step.name)
			if phase != "all" {
				return nil
			}
		}
	}
	if phase != "all" {
		return fmt.Errorf("unknown phase %q", phase)
	}
	return nil
}

func (c *campaign) command(dir, log string, env []string, name string, args ...string) error {
	started := time.Now()
	meta := map[string]any{"cwd": dir, "argv": append([]string{name}, args...), "env": env, "start": started.UTC()}
	line, _ := json.Marshal(meta)
	commands, err := os.OpenFile(filepath.Join(c.out, "commands.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer commands.Close()
	fmt.Fprintln(commands, string(line))
	f, err := os.OpenFile(filepath.Join(c.out, log), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, f, f
	cmd.Env = append(os.Environ(), env...)
	err = cmd.Run()
	result, _ := json.Marshal(map[string]any{"argv": append([]string{name}, args...), "elapsed_seconds": time.Since(started).Seconds(), "error": fmt.Sprint(err)})
	fmt.Fprintln(commands, string(result))
	if err != nil {
		return fmt.Errorf("%s %v: %w (see %s)", name, args, err, log)
	}
	return nil
}

func (c *campaign) snapshot(name, sha string) error {
	dir := filepath.Join(c.work, name)
	if data, err := os.ReadFile(filepath.Join(dir, ".research-revision")); err == nil && string(data) == sha {
		return nil
	}
	cmd := exec.Command("git", "archive", sha)
	cmd.Dir = c.root
	data, err := cmd.Output()
	if err != nil {
		return err
	}
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return os.WriteFile(filepath.Join(dir, ".research-revision"), []byte(sha), 0644)
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader || h.Typeflag == tar.TypeXHeader {
			continue
		}
		clean := filepath.Clean(h.Name)
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("invalid archive path %q", h.Name)
		}
		path := filepath.Join(dir, clean)
		if h.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}
		if h.Typeflag != tar.TypeReg {
			return fmt.Errorf("unsupported archive entry %q", h.Name)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, data, os.FileMode(h.Mode)); err != nil {
			return err
		}
	}
}

func (c *campaign) prepare() error {
	revisions := map[string]string{}
	for _, rev := range historical {
		revisions[rev.name] = rev.sha
	}
	env := map[string]any{"go": runtime.Version(), "os": runtime.GOOS, "arch": runtime.GOARCH, "cpus": runtime.NumCPU(), "primary_GOMAXPROCS": 1, "time": time.Now().UTC(), "revisions": revisions}
	data, _ := json.MarshalIndent(env, "", "  ")
	if err := os.WriteFile(filepath.Join(c.out, "environment.json"), append(data, '\n'), 0644); err != nil {
		return err
	}
	for _, rev := range historical {
		if err := c.snapshot(rev.name, rev.sha); err != nil {
			return err
		}
		for _, path := range []string{"pkg/vm/call_context_bench_test.go", "pkg/vm/pool_bench_test.go", "pkg/engine/session_benchmark_test.go"} {
			data, err := os.ReadFile(filepath.Join(c.root, path))
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(c.work, rev.name, path), data, 0644); err != nil {
				return err
			}
		}
		for _, pkg := range []string{"vm", "engine", "materialization"} {
			if err := c.build(rev.name, pkg, ""); err != nil {
				return err
			}
		}
	}
	for _, name := range []string{"independent", "two-word", "frame"} {
		if err := c.snapshot(name, historical[3].sha); err != nil {
			return err
		}
	}
	if err := c.prepareOverlays(); err != nil {
		return err
	}
	return c.recordFixtures()
}

func (c *campaign) recordFixtures() error {
	files := map[string]string{}
	for _, root := range []string{filepath.Join(c.root, bundle, "fixtures"), filepath.Join(c.root, "scripts/invocation-research")} {
		if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(c.root, path)
			files[rel] = digest(data)
			return nil
		}); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(files, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.out, "fixture-hashes.json"), append(data, '\n'), 0644)
}

func (c *campaign) binary(name, pkg string) string {
	return filepath.Join(c.work, name+"-"+pkg+".test")
}

func (c *campaign) build(name, pkg, overlay string) error {
	args := []string{"test", "-c", "-o", c.binary(name, pkg)}
	if overlay != "" {
		args = append(args, "-overlay="+overlay)
	}
	args = append(args, packagePath(pkg))
	if err := c.command(filepath.Join(c.work, name), "build.log", []string{"GOTOOLCHAIN=local", "CGO_ENABLED=0"}, "go", args...); err != nil {
		return err
	}
	if overlay != "" {
		test := "TestResearchInvocationContracts"
		if pkg == "components" {
			test = "TestResearchSharedLifecycle"
		}
		if pkg == "engine" {
			test = "TestResearchNativeRetention"
		}
		log := "discovery-" + name + "-" + pkg + ".txt"
		if err := os.WriteFile(filepath.Join(c.out, log), nil, 0644); err != nil {
			return err
		}
		if err := c.command(c.work, log, nil, c.binary(name, pkg), "-test.list=^"+test+"$"); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(c.out, log))
		if err != nil {
			return err
		}
		if !strings.Contains(string(data), test+"\n") {
			return fmt.Errorf("overlay test discovery empty: %s/%s", name, pkg)
		}
	}
	return nil
}

func (c *campaign) measure(prefix string, names []string, sels []selection, duration string) error {
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(c.out, prefix+"-"+name+".txt"), nil, 0644); err != nil {
			return err
		}
		for _, sel := range sels {
			if err := c.sample("warmup.log", name, sel, "50ms"); err != nil {
				return err
			}
		}
	}
	for i, order := range balancedOrders(names) {
		for _, name := range order {
			for _, sel := range sels {
				if err := c.sample(prefix+"-"+name+".txt", name, sel, duration); err != nil {
					return err
				}
			}
		}
		fmt.Printf("%s round %d/%d\n", prefix, i+1, 2*len(names))
	}
	args := make([]string, 0, len(names))
	for _, name := range names {
		args = append(args, filepath.Join(c.out, prefix+"-"+name+".txt"))
	}
	return c.command(c.root, prefix+"-benchstat.txt", nil, "benchstat", args...)
}

func (c *campaign) sample(log, name string, sel selection, duration string) error {
	return c.command(c.work, log, []string{"GOMAXPROCS=1"}, c.binary(name, sel.pkg), "-test.run=^$", "-test.bench="+sel.filter, "-test.benchmem", "-test.benchtime="+duration, "-test.cpu=1", "-test.count=1")
}

func (c *campaign) history() error {
	names := []string{"original", "reviewed", "task1", "batched"}
	if err := c.measure("historical", names, primary, "1s"); err != nil {
		return err
	}
	return c.measure("sequence-long", names, []selection{{"vm", "^BenchmarkCancellationSafepoint$/^HostCallSequence$/^Background$"}}, "3s")
}

func (c *campaign) prototypes() error {
	return c.measure("prototypes", []string{"batched", "independent", "two-word", "frame"}, []selection{
		{"vm", "^BenchmarkCancellationSafepoint$/^HostCallSequence$/^Background$"},
		{"vm", "^Benchmark(CallContext(HostLoop|BorrowedHostLoop)|ResearchWorkload)$"},
	}, "1s")
}

func (c *campaign) components() error {
	var cases []string
	for _, name := range []string{"GoPass", "CallPass", "Wrapper", "BoxValue", "BoxPointer", "Identity", "AtomicStoreCAS", "Plain", "Defer", "ScopeLookup", "ScopeNewSeal", "Occurrence", "PermitRevoke", "InvokeRevoke", "ResourceNewClose", "ResourceAdoptSettle", "PrivateReserveCancel"} {
		cases = append(cases, "^BenchmarkResearchComponent$/^"+name+"$")
	}
	for _, name := range []string{"separate", "shared"} {
		for _, mode := range []string{"untouched", "consulted"} {
			cases = append(cases, "^BenchmarkResearchLifecycle$/^"+name+"$/^"+mode+"$")
		}
	}
	if err := os.WriteFile(filepath.Join(c.out, "components-pooled.txt"), nil, 0644); err != nil {
		return err
	}
	for _, filter := range cases {
		if err := c.sample("warmup.log", "batched", selection{"components", filter}, "50ms"); err != nil {
			return err
		}
	}
	// Four rotations and each exact reversal balance pairwise order. Each cell
	// has eight independent processes; unlike the VM matrix, not every position
	// is occupied. Record this distinction rather than treating identical binary
	// copies as different experimental treatments.
	for i, order := range componentOrders(cases) {
		for _, filter := range order {
			if err := c.sample("components-pooled.txt", "batched", selection{"components", filter}, "1s"); err != nil {
				return err
			}
		}
		fmt.Printf("components round %d/8\n", i+1)
	}
	return c.command(c.root, "components-pooled-benchstat.txt", nil, "benchstat", filepath.Join(c.out, "components-pooled.txt"))
}

func (c *campaign) retention() error {
	for _, name := range []string{"batched", "independent", "two-word", "frame"} {
		if err := c.retentionVariant(name); err != nil {
			return err
		}
	}
	return c.command(c.work, "native-retention.txt", []string{"GOMAXPROCS=1", "FERRET_RESEARCH_RETENTION=1"}, c.binary("batched", "engine"), "-test.run=^TestResearchNativeRetention$", "-test.v", "-test.count=3")
}

func (c *campaign) retentionVariant(name string) error {
	for _, consultation := range []string{"untouched", "consulted", "late", "derived"} {
		for _, mode := range []string{"none", "first", "spill", "fixed16", "sparse32", "all"} {
			for _, count := range []string{"65536", "262144", "1048576"} {
				for repeat := range 3 {
					env := []string{"GOMAXPROCS=1", "FERRET_RESEARCH_RETENTION=1", "RESEARCH_MODE=" + mode, "RESEARCH_CONSULT=" + consultation, "RESEARCH_COUNT=" + count}
					if err := c.command(c.work, "retention-"+name+".jsonl", env, c.binary(name, "vm"), "-test.run=^TestResearchRetention$", "-test.v", "-test.count=1"); err != nil {
						return fmt.Errorf("repeat %d: %w", repeat, err)
					}
				}
			}
		}
	}
	fmt.Println("retention completed", name)
	return nil
}

func (c *campaign) profiles() error {
	for _, name := range []string{"original", "reviewed", "task1", "batched", "independent", "two-word", "frame"} {
		for _, kind := range []string{"cpu", "alloc"} {
			profile := filepath.Join(c.out, name+"-"+kind+".pprof")
			args := []string{"-test.run=^$", "-test.bench=^BenchmarkCallContextHostLoop$", "-test.benchtime=3s", "-test.cpu=1"}
			if kind == "cpu" {
				args = append(args, "-test.cpuprofile="+profile)
			} else {
				args = append(args, "-test.memprofile="+profile, "-test.memprofilerate=1")
			}
			if err := c.command(c.work, "profiles.log", []string{"GOMAXPROCS=1"}, c.binary(name, "vm"), args...); err != nil {
				return err
			}
			indices := []string{"cpu"}
			if kind == "alloc" {
				indices = []string{"alloc_space", "alloc_objects", "inuse_space"}
			}
			for _, index := range indices {
				if err := c.command(c.work, name+"-"+index+"-top.txt", nil, "go", "tool", "pprof", "-top", "-nodecount=30", "-sample_index="+index, c.binary(name, "vm"), profile); err != nil {
					return err
				}
			}
		}
	}
	return c.command(filepath.Join(c.work, "batched"), "escape.txt", []string{"GOTOOLCHAIN=local", "CGO_ENABLED=0"}, "go", "test", "-run=^$", "-overlay="+filepath.Join(c.work, "batched-overlay.json"), "-gcflags=github.com/MontFerret/ferret/v2/pkg/...=-m=2", "./pkg/vm", "./pkg/internal/invocation")
}

func (c *campaign) verify() error {
	for _, name := range []string{"batched", "independent", "two-word", "frame"} {
		args := []string{"test", "-race", "-count=3", "-json", "-overlay=" + filepath.Join(c.work, name+"-overlay.json"), "./pkg/vm", "./pkg/internal/invocation", "./pkg/internal/cleanup", "./pkg/internal/ownership", "./pkg/engine"}
		if err := c.command(filepath.Join(c.work, name), "race-"+name+".jsonl", []string{"CGO_ENABLED=1", "GOTOOLCHAIN=local"}, "go", args...); err != nil {
			return err
		}
	}
	return nil
}

func (c *campaign) smoke() error {
	for _, name := range []string{"batched", "independent", "two-word", "frame"} {
		if err := c.command(c.work, "smoke-"+name+".txt", nil, c.binary(name, "vm"), "-test.run=^TestResearchInvocationContracts$", "-test.v", "-test.bench=^BenchmarkResearchWorkload$", "-test.benchtime=1x", "-test.cpu=1"); err != nil {
			return err
		}
	}
	if err := c.command(c.work, "smoke-components.txt", nil, c.binary("batched", "components"), "-test.run=^TestResearchSharedLifecycle$", "-test.v", "-test.bench=^BenchmarkResearch(Component|Lifecycle)$", "-test.benchtime=1x", "-test.cpu=1"); err != nil {
		return err
	}
	return c.command(c.work, "smoke-native.txt", []string{"FERRET_RESEARCH_RETENTION=1"}, c.binary("batched", "engine"), "-test.run=^TestResearchNativeRetention$", "-test.v", "-test.count=1")
}

func (c *campaign) writeOverlay(name string, replacements map[string]string) error {
	data, err := json.MarshalIndent(map[string]any{"Replace": replacements}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.work, name+"-overlay.json"), append(data, '\n'), 0644)
}
