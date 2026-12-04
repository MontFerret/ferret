package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var errDisabledSuite = errors.New("all benchmark families in this suite are disabled")

type job struct {
	role       string
	scheduled  time.Time
	source     string
	pages      string
	output     string
	suite      string
	policyFile string
	sha        string
	run        string
	runURL     string
	stableTag  string
	stableSHA  string
	samples    int
}

func (j job) execute(ctx context.Context, report io.Writer, canonical bool) error {
	p, err := loadPolicy(j.policyFile)
	if err != nil {
		return err
	}

	p.config, err = readSuiteConfig(ctx, j.policyFile, j.suite)
	if err != nil {
		return err
	}
	e, err := currentEnvironment(ctx, j.source, p)
	if err != nil {
		return err
	}

	var sha bytes.Buffer
	if err := runCmd(ctx, j.source, &sha, "git", "rev-parse", "HEAD"); err != nil {
		return err
	}

	target := j.sha
	if j.role == "release" {
		target = j.stableSHA
	}
	if strings.TrimSpace(sha.String()) != target {
		return fmt.Errorf("checkout differs from requested SHA %s", j.sha)
	}

	if err := os.MkdirAll(j.output, 0o755); err != nil {
		return err
	}

	fmt.Fprintf(report, "# %s benchmarks\n\nCommit `%s` on %s %s (%s, %s, %d logical CPUs, GOMAXPROCS=%d).\n\n",
		j.suite, target, e.Image, e.ImageVersion, e.Go, e.CPU, e.CPUs, e.Procs)

	m := &measurement{ID: j.run, Suite: j.suite, SHA: target, Environment: e, Samples: j.samples, RunURL: j.runURL, At: time.Now().UTC()}
	if !canonical {
		return j.diagnostic(ctx, report, p, m)
	}

	return j.nightly(ctx, report, p, m)
}

func (j job) diagnostic(ctx context.Context, report io.Writer, p policy, m *measurement) error {
	if err := j.record(ctx, p, j.source, filepath.Join(j.output, "diagnostic"), m); err != nil {
		if errors.Is(err, errDisabledSuite) {
			fmt.Fprintln(report, err)

			return nil
		}

		return err
	}

	storage := newStore(j.pages, j.suite)
	current, err := storage.load()
	if err != nil {
		return err
	}

	baseID := current.Previous[m.Environment.cohort()]
	fmt.Fprintf(report, "Collected %d fresh samples for %d benchmark series. Raw output and metadata are in the run artifacts.\n", m.Samples, len(m.Rows))
	if baseID == "" {
		fmt.Fprintln(report, "\nNo compatible nightly reference is available on this runner.")

		return nil
	}

	base, err := storage.get(baseID)
	if err != nil {
		return err
	}

	fmt.Fprintf(report, "\nDescriptive comparison against nightly `%s`.\n\n", base.SHA)
	for id, row := range m.Rows {
		previous := base.Rows[id]
		if previous.Method != row.Method {
			continue
		}

		for _, metric := range metrics {
			before, after := previous.Values[metric], row.Values[metric]
			if len(before) == 0 || len(after) == 0 {
				continue
			}

			result := describe(base, m, row, metric, "previous", before, after)
			limits := p.limits(row, metric)
			if crosses(result, limits.Warning, limits.Floor) {
				fmt.Fprintf(report, "- `%s` %s: %.5g → %.5g (%s)\n", id, metric, result.Old, result.New, deltaText(result))
			}
		}
	}

	return nil
}

func (j job) nightly(ctx context.Context, report io.Writer, p policy, m *measurement) error {
	storage := newStore(j.pages, j.suite)
	current, err := storage.load()
	if err != nil {
		return err
	}
	result := product{Run: j.run, SHA: j.sha, Suite: j.suite, Role: j.role}
	if j.role == "confirm" {
		work, err := os.MkdirTemp("", "benchmonitor-pairs-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(work)
		runner := &pairRunner{source: j.source, work: work, raw: j.output, policy: p, binaries: make(map[string]string), inventories: make(map[string]workloads), roots: map[string]string{j.sha: j.source}}
		defer runner.close()
		limit, cancel := context.WithTimeout(ctx, 240*time.Minute)
		defer cancel()
		err = collectConfirmations(limit, report, p, storage, current, runner, &result, m.Environment, j.runURL)
		if err != nil {
			return err
		}
	} else {
		m.AcquiredAt, m.At = m.At, j.scheduled
		cohort := m.Environment.cohort()
		cached := current.Measured[cohort+"/"+m.SHA]
		if j.role == "release" {
			m.ID = "release-" + m.ID
			m.Release = j.stableTag
			cached = current.Stable[cohort]
			if cached != "" {
				release, err := storage.get(cached)
				if err != nil {
					return err
				}
				if release.SHA != m.SHA || release.Release != m.Release {
					cached = ""
				}
			}
			if cached == "" {
				cached = current.Measured[cohort+"/"+m.SHA]
			}
		}
		if cached != "" {
			result.Measurement = cached
			fmt.Fprintf(report, "Reusing complete %s measurement %s.\n", j.role, cached)
		} else {
			raw := filepath.Join(j.output, "raw")
			if err := j.record(ctx, p, j.source, raw, m); errors.Is(err, errDisabledSuite) {
				result.Disabled = true
				fmt.Fprintln(report, err)
			} else if err != nil {
				return err
			} else {
				if err := newStore(filepath.Join(j.output, "normalized"), j.suite).write(m); err != nil {
					return err
				}
				result.Measurement = m.ID
				if j.role == "candidate" {
					script := filepath.Join(filepath.Dir(p.config.makefile), "scripts", "combine-benchmark-samples.sh")
					if err := runCmd(ctx, j.source, report, "bash", script, raw, j.suite, filepath.Join(j.output, "benchmark-"+j.suite+"-output.txt")); err != nil {
						return err
					}
				}
			}
		}
	}
	if result.Measurement != "" {
		fmt.Fprintf(report, "Complete %s measurement %s. The publication job reports which references were available and how many workloads it screened.\n", j.role, result.Measurement)
	}
	return writeJSON(filepath.Join(j.output, "product.json"), result)
}

func (j job) record(ctx context.Context, p policy, root, raw string, m *measurement) error {
	if err := j.writeMetadata(raw, m); err != nil {
		return err
	}

	w, err := inventory(ctx, root, j.suite, p)
	if err != nil {
		return fmt.Errorf("benchmark inventory: %w", err)
	}

	m.Module = w.Module
	if err := j.writeMetadata(raw, m); err != nil {
		return err
	}

	for _, pkg := range w.Packages {
		if len(pkg.enabled(p)) > 0 {
			return collect(ctx, root, raw, m, p, w)
		}
	}

	if len(w.Packages) == 0 {
		return fmt.Errorf("no benchmark families discovered for %s", m.Suite)
	}

	return errDisabledSuite
}

func (j job) writeMetadata(raw string, m *measurement) error {
	metadata := *m
	metadata.Rows = nil

	return writeJSON(filepath.Join(raw, "metadata.json"), metadata)
}
