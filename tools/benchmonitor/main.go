package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	if err := dispatch(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func dispatch(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("expected latest-release, nightly, diagnostic, publish, finish-chart, approve, maintenance or report")
	}

	action := args[0]
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	var j job
	flags.StringVar(&j.role, "role", "candidate", "candidate, release, or confirm")
	producer := flags.String("producer", "", "run ID and attempt of the producing job")
	scheduled := flags.String("scheduled-at", "", "creation timestamp of the scheduled workflow run")
	flags.StringVar(&j.source, "source", ".", "benchmark checkout")
	flags.StringVar(&j.pages, "pages", "pages", "Pages checkout")
	flags.StringVar(&j.output, "output", "bench-results", "product and raw artifact destination")
	flags.StringVar(&j.suite, "suite", "", "unit or integration")
	flags.StringVar(&j.policyFile, "policy", ".github/benchmark-policy.json", "reviewed benchmark policy")
	flags.StringVar(&j.sha, "sha", os.Getenv("GITHUB_SHA"), "exact target commit")
	flags.StringVar(&j.stableTag, "stable-tag", "", "published stable release tag")
	flags.StringVar(&j.stableSHA, "stable-sha", "", "peeled stable release commit")
	flags.IntVar(&j.samples, "samples", sampleCount, "fresh-process sample count")
	input := flags.String("input", "", "artifact input directory or generated chart JSON")
	operation := flags.String("operation", "", "maintenance operation")
	run := flags.String("run-id", "", "successful benchmark run ID and attempt")
	selected := flags.String("series", "", "comma-separated series selectors")
	preview := flags.String("preview", "", "approved preview digest")
	reason := flags.String("reason", "", "audit justification")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}

	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}

	j.run = os.Getenv("GITHUB_RUN_ID") + "-" + os.Getenv("GITHUB_RUN_ATTEMPT")
	j.runURL = os.Getenv("GITHUB_SERVER_URL") + "/" + os.Getenv("GITHUB_REPOSITORY") + "/actions/runs/" + strings.Split(j.run, "-")[0]
	if *scheduled != "" {
		var err error
		j.scheduled, err = time.Parse(time.RFC3339, *scheduled)
		if err != nil {
			return err
		}
	}
	switch action {
	case "latest-release":
		return latestRelease(os.Stdin, out)
	case "nightly", "diagnostic":
		return runMeasurement(ctx, action, j, out)
	case "publish":
		if err := assertWorkflow("schedule", "benchmark-nightly.yml"); err != nil {
			return err
		}

		if !runPattern.MatchString(j.run) || !shaPattern.MatchString(j.sha) || j.sha != os.Getenv("GITHUB_SHA") {
			return fmt.Errorf("publication requires the exact scheduled commit")
		}

		if !validSuite(j.suite) || !validRole(j.role) {
			return fmt.Errorf("invalid publication scope")
		}
		p, err := loadPolicy(j.policyFile)
		if err != nil {
			return err
		}
		chart, err := stagePublication(j, *input, *producer, p, out)
		if err != nil {
			return err
		}
		if file := os.Getenv("GITHUB_OUTPUT"); file != "" {
			f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = fmt.Fprintf(f, "chart=%t\n", chart)
			return err
		}
		return nil
	case "finish-chart":
		if err := assertWorkflow("schedule", "benchmark-nightly.yml"); err != nil {
			return err
		}

		if !validSuite(j.suite) || !shaPattern.MatchString(j.sha) || j.sha != os.Getenv("GITHUB_SHA") {
			return fmt.Errorf("invalid chart suite or SHA")
		}

		if !validProducer(j.run, *producer) {
			return fmt.Errorf("invalid chart producer")
		}
		m, err := newStore(j.pages, j.suite).get(*producer)
		if err != nil {
			return err
		}
		if m.SHA != j.sha || !m.At.Equal(j.scheduled) || m.Release != "" {
			return fmt.Errorf("chart does not match published candidate")
		}
		return saveChart(j.pages, *input, m)
	case "preview", "approve", "maintenance":
		if err := assertWorkflow("workflow_dispatch", "benchmark-maintenance.yml"); err != nil {
			return err
		}

		r := maintenance{Operation: *operation, SourceRun: *run, Series: *selected, Suite: j.suite, Reason: *reason, Preview: *preview, ActionRun: j.run, Requester: os.Getenv("GITHUB_ACTOR"), At: time.Now().UTC()}
		if action == "preview" {
			p, err := loadPolicy(j.policyFile)
			if err != nil {
				return err
			}
			hash, err := previewMaintenance(j.pages, p, r, filepath.Join(j.output, "baseline-preview.json"), out)
			if err != nil {
				return err
			}
			if file := os.Getenv("GITHUB_OUTPUT"); file != "" {
				f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					return err
				}
				defer f.Close()
				_, err = fmt.Fprintln(f, "digest="+hash)
				return err
			}
			return nil
		}
		api, err := actionAPI()
		if err != nil {
			return err
		}
		r.Reviewer, err = api.maintenanceReviewer(ctx, os.Getenv("GITHUB_RUN_ID"))
		if err != nil {
			return err
		}
		if action == "approve" {
			fmt.Fprintf(out, "Verified environment approval by %s.\n", r.Reviewer)
			return nil
		}
		p, err := loadPolicy(j.policyFile)
		if err != nil {
			return err
		}
		return applyMaintenance(j.pages, p, r)
	case "report":
		if err := assertWorkflow("schedule", "benchmark-nightly.yml"); err != nil {
			return err
		}

		api, err := actionAPI()
		if err != nil {
			return err
		}

		return reportIncidents(ctx, j.pages, api)
	default:
		return fmt.Errorf("unknown benchmark monitor action %q", action)
	}
}

func runMeasurement(ctx context.Context, action string, j job, out io.Writer) error {
	source, err := filepath.Abs(j.source)
	if err != nil {
		return err
	}

	j.source = source
	if !validSuite(j.suite) || !shaPattern.MatchString(j.sha) || j.samples < 1 || j.samples > 20 {
		return fmt.Errorf("benchmarking requires a unit/integration suite, exact SHA and 1–20 samples")
	}

	canonical := action == "nightly"
	if canonical {
		if err := assertWorkflow("schedule", "benchmark-nightly.yml"); err != nil {
			return err
		}

		if !runPattern.MatchString(j.run) || j.sha != os.Getenv("GITHUB_SHA") || j.samples != sampleCount {
			return fmt.Errorf("invalid canonical run, SHA or sample count")
		}

		if !validRole(j.role) || j.scheduled.IsZero() || (j.role == "release" && (stableVersion(j.stableTag) == nil || !shaPattern.MatchString(j.stableSHA))) {
			return fmt.Errorf("invalid scheduled stable release")
		}
	}

	return j.execute(ctx, out, canonical)
}

func assertWorkflow(event, workflow string) error {
	repository := os.Getenv("GITHUB_REPOSITORY")
	ref := os.Getenv("GITHUB_WORKFLOW_REF")
	if repository == "" || os.Getenv("GITHUB_EVENT_NAME") != event || os.Getenv("GITHUB_REF") != "refs/heads/main" ||
		ref != repository+"/.github/workflows/"+workflow+"@refs/heads/main" {
		return fmt.Errorf("canonical benchmark operation requires %s on trusted main", workflow)
	}

	return nil
}

func actionAPI() (githubAPI, error) {
	const repoPattern = "^[a-zA-Z0-9-]+/[a-zA-Z0-9._-]+$"
	api := githubAPI{base: os.Getenv("GITHUB_API_URL"), token: os.Getenv("GH_TOKEN"),
		repository: os.Getenv("GITHUB_REPOSITORY"), client: &http.Client{Timeout: 30 * time.Second}}
	if !strings.HasPrefix(api.base, "https://") || api.token == "" || !regexp.MustCompile(repoPattern).MatchString(api.repository) {
		return api, fmt.Errorf("invalid GitHub API environment")
	}

	return api, nil
}

func validRole(role string) bool {
	return role == "candidate" || role == "release" || role == "confirm"
}
