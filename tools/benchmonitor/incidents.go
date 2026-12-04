package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

type (
	incident struct {
		key      string
		family   seriesRef
		findings []incidentFinding
	}

	incidentFinding struct {
		id string
		finding
	}

	incidentBody struct {
		Title  string   `json:"title,omitempty"`
		Body   string   `json:"body"`
		Labels []string `json:"labels,omitempty"`
	}
)

func reportIncidents(ctx context.Context, pages string, g githubAPI) error {
	families := make(map[string]*incident)
	for _, suite := range []string{"unit", "integration"} {
		current, err := newStore(pages, suite).load()
		if err != nil {
			return err
		}

		for _, id := range slices.Sorted(maps.Keys(current.Findings)) {
			f := current.Findings[id]
			ref := f.Latest.Series
			key := digest([]string{ref.Module, ref.Package, ref.Family})
			if families[key] == nil {
				families[key] = &incident{key: key, family: ref}
			}

			families[key].findings = append(families[key].findings, incidentFinding{id: id, finding: f})
		}
	}

	if len(families) == 0 {
		return nil
	}

	existing, err := g.incidents(ctx)
	if err != nil {
		return err
	}

	for _, key := range slices.Sorted(maps.Keys(families)) {
		if err := g.reconcile(ctx, *families[key], existing[key]); err != nil {
			return err
		}
	}

	return nil
}

func (g githubAPI) incidents(ctx context.Context) (map[string][]githubIssue, error) {
	issues := make(map[string][]githubIssue)
	for page := 1; ; page++ {
		route := fmt.Sprintf("/issues?state=all&creator=%s&per_page=100&page=%d", url.QueryEscape("github-actions[bot]"), page)
		var batch []githubIssue
		if err := g.request(ctx, http.MethodGet, route, nil, &batch); err != nil {
			return nil, err
		}

		for _, issue := range batch {
			if issue.PullRequest != nil {
				continue
			}

			_, rest, found := strings.Cut(issue.Body, "<!-- ferret-performance:")
			if key, _, end := strings.Cut(rest, " -->"); found && end && len(key) == 64 {
				issues[key] = append(issues[key], issue)
			}
		}

		if len(batch) < 100 {
			break
		}
	}

	return issues, nil
}

func (g githubAPI) reconcile(ctx context.Context, inc incident, existing []githubIssue) error {
	var open, closed githubIssue
	for _, issue := range existing {
		switch issue.State {
		case "open":
			if issue.Number > open.Number {
				open = issue
			}
		case "closed":
			if issue.ClosedAt.After(closed.ClosedAt) {
				closed = issue
			}
		}
	}

	if open.Number > 0 {
		current, err := issueSection(open.Body, inc, closed, false)
		if err != nil {
			return err
		}

		if current == open.Body {
			return nil
		}

		return g.request(ctx, http.MethodPatch, fmt.Sprintf("/issues/%d", open.Number), incidentBody{Body: current}, nil)
	}

	fresh := false
	for _, f := range inc.findings {
		if f.Latest.Outcome == "confirmed" && f.Latest.At.After(closed.ClosedAt) {
			fresh = true

			break
		}
	}

	if !fresh {
		return nil
	}

	labels := []string{"performance", "regression", "automated"}
	for _, label := range labels {
		if err := g.ensureLabel(ctx, label); err != nil {
			return err
		}
	}

	body, err := issueSection("", inc, closed, true)
	if err != nil {
		return err
	}

	title := fmt.Sprintf("[Performance] %s regression in %s", inc.family.Family, inc.family.Package)

	return g.request(ctx, http.MethodPost, "/issues", incidentBody{Title: title, Body: body, Labels: labels}, nil)
}

func (g githubAPI) ensureLabel(ctx context.Context, label string) error {
	route := "/labels/" + url.PathEscape(label)
	err := g.request(ctx, http.MethodGet, route, nil, nil)
	var requestError *apiError
	if !errors.As(err, &requestError) || requestError.Status != http.StatusNotFound {
		return err
	}

	err = g.request(ctx, http.MethodPost, "/labels", map[string]string{"name": label, "color": "d93f0b"}, nil)
	if errors.As(err, &requestError) && requestError.Status == http.StatusUnprocessableEntity {
		return g.request(ctx, http.MethodGet, route, nil, nil)
	}

	return err
}

func issueSection(body string, inc incident, closed githubIssue, create bool) (string, error) {
	start := "<!-- ferret-performance:" + inc.key + " -->"
	const end = "<!-- /ferret-performance -->"
	var section strings.Builder
	fmt.Fprintln(&section, start)
	fmt.Fprintln(&section, "## Confirmed benchmark regression")
	if closed.Number > 0 {
		fmt.Fprintf(&section, "\nPrevious incident #%d.\n", closed.Number)
	}

	omitted := 0
	for _, f := range inc.findings {
		if !f.Latest.At.After(closed.ClosedAt) {
			continue
		}

		cell := "<!-- ferret-finding:" + digest(f.id) + " -->"
		const cellEnd = "<!-- /ferret-finding -->"
		e := f.Reported
		var row strings.Builder
		if !e.At.After(closed.ClosedAt) {
			// An episode may start from fresh confirmation with the same magnitude as
			// the closed issue. Keep its original evidence until a material change.
			if _, rest, found := strings.Cut(body, cell); found {
				if prior, _, found := strings.Cut(rest, cellEnd); found {
					fmt.Fprintln(&row, cell+prior+cellEnd)
				}
			}

			e = f.Latest
		}

		if row.Len() == 0 {
			fmt.Fprintln(&row, cell)
			fmt.Fprintf(&row, "\n### %s · %s · %s · %s\n\n", markdownValue(e.Series.Name), e.Metric, e.Outcome, markdownValue(e.Candidate.Environment.label()))
			if e.Outcome == "accepted" {
				fmt.Fprintf(&row, "Accepted at [`%s`](%s) with the maintainer justification below.\n\n> %s\n",
					e.Candidate.SHA, e.Candidate.RunURL, strings.ReplaceAll(markdownValue(e.Note), "\n", "\n> "))
			} else {
				renderEvidence(&row, e)
			}

			fmt.Fprintln(&row, cellEnd)
		}

		if section.Len()+row.Len() > 56_000 {
			omitted++

			continue
		}

		section.WriteString(row.String())
	}

	if omitted > 0 {
		fmt.Fprintf(&section, "\n%d additional findings appear in the linked workflow summaries and artifacts.\n", omitted)
	}

	fmt.Fprint(&section, "\n", end)
	if create {
		return section.String(), nil
	}

	prefix, rest, found := strings.Cut(body, start)
	_, suffix, complete := strings.Cut(rest, end)
	if !found || !complete {
		return "", fmt.Errorf("managed incident block is incomplete for %s", inc.key)
	}

	return prefix + section.String() + suffix, nil
}

func renderEvidence(row *strings.Builder, e evidence) {
	fmt.Fprintf(row, "| Baseline | Candidate | Change | Paired evidence |\n|---|---|---|---|\n| %.6g | %.6g | %s | p=%.5g, Holm p=%.5g, n=%d |\n\n",
		e.Old, e.New, deltaText(e), e.P, e.AdjustedP, e.Pairs)
	fmt.Fprintf(row, "Baseline (%s) [`%s`](%s#artifacts) · candidate [`%s`](%s#artifacts) · [confirmation run and raw pairs](%s#artifacts).\n\n",
		e.Reference, e.Base.SHA, e.Base.RunURL, e.Candidate.SHA, e.Candidate.RunURL, e.ConfirmationURL)
	if before, _, ok := strings.Cut(e.Base.RunURL, "/actions/runs/"); ok {
		fmt.Fprintf(row, "Suspected range [`%s...%s`](%s/compare/%s...%s).\n\n",
			e.Base.SHA[:10], e.Candidate.SHA[:10], before, e.Base.SHA, e.Candidate.SHA)
	}

	env := e.PairEnvironment
	fmt.Fprintf(row, "Confirmation runner %s %s, %s/%s, %s, %d logical CPUs, GOMAXPROCS=%d, %s.\n\n",
		env.Image, env.ImageVersion, env.OS, env.Arch, env.CPU, env.CPUs, env.Procs, env.Go)
	fmt.Fprintf(row, "From separate checkouts of the two SHAs, use the recorded toolchain and run fresh processes in alternating order.\n\n%s\n",
		"    CGO_ENABLED=0 GOMAXPROCS="+fmt.Sprint(env.Procs)+" go test "+shellQuote(e.Series.Package)+" -run '^$' -bench "+shellQuote(exactFilter(e.Series.Name))+" -benchmem -count=1 -benchtime="+shellQuote(env.BenchTime)+" -timeout="+shellQuote(env.Timeout))
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func markdownValue(s string) string {
	return strings.NewReplacer("<", "&lt;", ">", "&gt;", "`", "&#96;", "|", "&#124;").Replace(s)
}
