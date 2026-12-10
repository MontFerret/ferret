package main

import (
	"os"
	"path/filepath"
)

func (c *campaign) prepareOverlays(names ...string) error {
	if len(names) == 0 {
		names = []string{"batched", "independent", "two-word", "frame"}
	}
	for _, name := range names {
		dir := filepath.Join(c.work, name)
		replacements := map[string]string{}
		for _, fixture := range []struct{ target, source string }{
			{"pkg/vm/invocation_research_test.go", "vm.go.txt"},
			{"pkg/internal/invocation/research_test.go", "components.go.txt"},
			{"pkg/engine/invocation_research_test.go", "engine.go.txt"},
		} {
			replacements[filepath.Join(dir, fixture.target)] = filepath.Join(c.root, bundle, "fixtures", fixture.source)
		}
		if name != "batched" {
			data, err := os.ReadFile(filepath.Join(dir, "pkg/vm/cleanup_route.go"))
			if err != nil {
				return err
			}
			source := string(data)
			if name == "independent" {
				source, err = replaceOnce(source, "size := 16", "size := 1")
			} else {
				source, err = twoWord(source)
			}
			if err != nil {
				return err
			}
			if name == "frame" || name == "frame-merged" {
				source, err = replaceOnce(source, "slots []hostAttempt", "slots []hostAttempt\n\tframe *researchFrame")
				if err != nil {
					return err
				}
				source += `
// This frame is private to dispatch; no callback-visible view points to it.
type researchFrame struct { attempt *hostAttempt }

func (r *cleanupRoute) enterResearchFrame(a *hostAttempt) *researchFrame {
	f := r.frame
	if f == nil { f = &researchFrame{}; r.frame = f }
	if f.attempt != nil { f = &researchFrame{} }
	f.attempt = a
	return f
}
`
			}
			generated := filepath.Join(c.work, name+"-cleanup_route.go")
			if err := writeHashed(generated, []byte(source)); err != nil {
				return err
			}
			replacements[filepath.Join(dir, "pkg/vm/cleanup_route.go")] = generated
			if name != "independent" {
				data, err := os.ReadFile(filepath.Join(dir, "pkg/vm/call_host.go"))
				if err != nil {
					return err
				}
				source, err := replaceOnce(string(data), "ctx.descriptor.Load().host.scope.Defer(secondary)", "ctx.host.scope.Defer(secondary)")
				if err != nil {
					return err
				}
				if name == "frame" {
					source, err = replaceOnce(source, "ctx := route.nextHostAttempt()", "ctx := route.nextHostAttempt()\n\tframe := route.enterResearchFrame(ctx)\n\tdefer func() { frame.attempt = nil }()")
					if err != nil {
						return err
					}
				}
				if name == "frame-merged" {
					source, err = replaceOnce(source, "ctx := route.nextHostAttempt()", "ctx := route.nextHostAttempt()\n\tframe := route.enterResearchFrame(ctx)")
					if err != nil {
						return err
					}
					source, err = replaceOnce(source, "defer func() {\n\t\tif secondary := ctx.finish()", "defer func() {\n\t\tframe.attempt = nil\n\t\tif secondary := ctx.finish()")
					if err != nil {
						return err
					}
				}
				generated := filepath.Join(c.work, name+"-call_host.go")
				if err := writeHashed(generated, []byte(source)); err != nil {
					return err
				}
				replacements[filepath.Join(dir, "pkg/vm/call_host.go")] = generated
				// Replace the embedded-slot assertion with a representation-independent
				// allocation check for rejected dispatch, preserving the callback count.
				data, err = os.ReadFile(filepath.Join(dir, "pkg/vm/call_host_test.go"))
				if err != nil {
					return err
				}
				source, err = replaceOnce(string(data), "if len(route.slots) != 1 {", "if testing.AllocsPerRun(10, func() { callCachedHostFunction(&route, newExecutionCancellation(ctx), &callDescriptor{ArgStart: 1, ArgCount: argCount}, cacheFn, reg, &scratch) }) != 0 {")
				if err != nil {
					return err
				}
				generated = filepath.Join(c.work, name+"-call_host_test.go")
				if err := writeHashed(generated, []byte(source)); err != nil {
					return err
				}
				replacements[filepath.Join(dir, "pkg/vm/call_host_test.go")] = generated
			}
		}
		if err := c.writeOverlay(name, replacements); err != nil {
			return err
		}
		if err := c.build(name, "vm", filepath.Join(c.work, name+"-overlay.json")); err != nil {
			return err
		}
		if name == "batched" {
			for _, pkg := range []string{"components", "engine"} {
				if err := c.build(name, pkg, filepath.Join(c.work, name+"-overlay.json")); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
