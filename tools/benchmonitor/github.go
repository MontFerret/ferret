package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type (
	githubAPI struct {
		client     *http.Client
		base       string
		token      string
		repository string
	}

	apiError struct {
		Path   string
		Detail string
		Status int
	}

	githubIssue struct {
		ClosedAt    time.Time             `json:"closed_at"`
		PullRequest *struct{ URL string } `json:"pull_request"`
		Title       string
		Body        string
		State       string
		Number      int
	}
)

func (e *apiError) Error() string {
	return fmt.Sprintf("GitHub %s returned HTTP %d: %s", e.Path, e.Status, e.Detail)
}

func (g githubAPI) request(ctx context.Context, method, route string, data, output any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}

	var body io.Reader
	if data != nil {
		body = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, g.base+"/repos/"+g.repository+route, body)
	if err != nil {
		return err
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+g.token)
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	response, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 2048))

		return &apiError{Status: response.StatusCode, Path: route, Detail: strings.TrimSpace(string(detail))}
	}

	if output == nil {
		_, err := io.Copy(io.Discard, response.Body)

		return err
	}

	return json.NewDecoder(response.Body).Decode(output)
}

func (g githubAPI) maintenanceReviewer(ctx context.Context, run string) (string, error) {
	const name = "benchmark-maintenance"
	var environment struct {
		ProtectionRules []struct {
			Type      string
			Reviewers []json.RawMessage
		} `json:"protection_rules"`
		ID int64
	}
	if err := g.request(ctx, http.MethodGet, "/environments/"+name, nil, &environment); err != nil {
		return "", err
	}

	protected := false
	for _, rule := range environment.ProtectionRules {
		if rule.Type == "required_reviewers" && len(rule.Reviewers) > 0 {
			protected = true

			break
		}
	}

	if !protected || environment.ID == 0 {
		return "", fmt.Errorf("environment %s requires configured reviewers", name)
	}

	var approvals []struct {
		State        string
		User         struct{ Login string }
		Environments []struct {
			Name string
			ID   int64
		}
	}
	if err := g.request(ctx, http.MethodGet, "/actions/runs/"+url.PathEscape(run)+"/approvals", nil, &approvals); err != nil {
		return "", err
	}

	for _, approval := range approvals {
		for _, item := range approval.Environments {
			if item.ID == environment.ID && item.Name == name && approval.State == "approved" && approval.User.Login != "" {
				return approval.User.Login, nil
			}
		}
	}

	return "", fmt.Errorf("run %s has no approval for the %s environment", run, name)
}
