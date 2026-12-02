package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Masterminds/semver/v3"
)

func stableVersion(tag string) *semver.Version {
	if !strings.HasPrefix(tag, "v2.") {
		return nil
	}
	v, err := semver.StrictNewVersion(tag[1:])
	if err != nil || v.Prerelease() != "" {
		return nil
	}
	return v
}

// Match API publication's lexical tie-break for versions with equal precedence.
func newerRelease(left, right string) bool {
	l, r := stableVersion(left), stableVersion(right)
	return l != nil && (r == nil || l.GreaterThan(r) || (l.Equal(r) && left > right))
}

func latestRelease(input io.Reader, out io.Writer) error {
	var pages [][]struct {
		Tag        string `json:"tag_name"`
		Published  string `json:"published_at"`
		Draft      bool
		Prerelease bool
	}
	if err := json.NewDecoder(input).Decode(&pages); err != nil {
		return err
	}
	var latest string
	for _, page := range pages {
		for _, release := range page {
			if !release.Draft && !release.Prerelease && release.Published != "" && newerRelease(release.Tag, latest) {
				latest = release.Tag
			}
		}
	}
	_, err := fmt.Fprintln(out, latest)
	return err
}
