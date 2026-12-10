package main

import "path/filepath"

func (c *campaign) coldProfiles() error {
	for _, sample := range []struct{ name, pkg, filter string }{
		{name: "workloads", pkg: "vm", filter: "^BenchmarkResearchWorkload$/^(private|cleanup-failure|workers)$"},
		{name: "components", pkg: "components", filter: "^BenchmarkResearchComponent$/^(Wrapper|Identity|AtomicStoreCAS|ScopeNewSeal|Occurrence|PermitRevoke|InvokeRevoke|ResourceAdoptSettle)$"},
		{name: "lifecycle", pkg: "components", filter: "^BenchmarkResearchLifecycle$"},
	} {
		if err := c.captureProfile("cold-"+sample.name, "batched", sample.pkg, sample.filter, "500ms"); err != nil {
			return err
		}
	}
	return nil
}

func (c *campaign) captureProfile(label, treatment, pkg, filter, duration string) error {
	for _, kind := range []string{"cpu", "alloc"} {
		profile := filepath.Join(c.out, label+"-"+kind+".pprof")
		args := []string{"-test.run=^$", "-test.bench=" + filter, "-test.benchtime=" + duration, "-test.cpu=1"}
		if kind == "cpu" {
			args = append(args, "-test.cpuprofile="+profile)
		} else {
			args = append(args, "-test.memprofile="+profile, "-test.memprofilerate=1")
		}
		if err := c.command(c.work, label+"-profiles.log", []string{"GOMAXPROCS=1"}, c.binary(treatment, pkg), args...); err != nil {
			return err
		}
		indices := []string{"cpu"}
		if kind == "alloc" {
			indices = []string{"alloc_space", "alloc_objects", "inuse_space"}
		}
		for _, index := range indices {
			if err := c.command(c.work, label+"-"+index+"-top.txt", nil, "go", "tool", "pprof", "-top", "-nodecount=30", "-sample_index="+index, c.binary(treatment, pkg), profile); err != nil {
				return err
			}
		}
	}
	return nil
}
