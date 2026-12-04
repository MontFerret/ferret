package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	sampleCount = 5
	pairCount   = 16
	storePath   = "dev/bench/monitor/v1"
	alpha       = 0.05
)

var (
	metrics    = []string{"ns/op", "B/op", "allocs/op"}
	shaPattern = regexp.MustCompile("^[a-f0-9]{40}$")
	runPattern = regexp.MustCompile("^[1-9][0-9]*-[1-9][0-9]*$")
)

type (
	environment struct {
		Go           string
		OS           string
		Arch         string
		CPU          string
		Image        string
		ImageVersion string
		Settings     string
		BenchTime    string
		Timeout      string
		Epoch        string
		CPUs         int
		Procs        int
	}

	measurement struct {
		SourceID    string `json:",omitempty"`
		AcquiredAt  time.Time
		At          time.Time
		Rows        map[string]series
		ID          string
		Suite       string
		Module      string
		SHA         string
		Release     string
		RunURL      string
		Environment environment
		Samples     int
	}

	series struct {
		Package    string
		Name       string
		Family     string
		Method     string
		Values     map[string][]float64
		Iterations []int
	}

	policy struct {
		config  suiteConfig
		Renames map[string]string
		Epoch   string
		Rules   []rule
	}

	rule struct {
		Thresholds  map[string]threshold
		Package     string
		Family      string
		Name        string
		Status      string
		Run         string
		Phase       string
		Reason      string
		InputImport string `json:"input_import,omitempty"`
		Inputs      []string
		Critical    bool
	}

	threshold struct {
		Warning     float64
		Significant float64
		Floor       float64
	}

	state struct {
		Evaluated       map[string]bool
		ComparedRelease map[string]string
		Bootstrap       map[string]string
		Previous        map[string]string
		Accepted        acceptedBaselines
		Stable          map[string]string
		Pending         map[string]check
		Progress        map[string]evidence
		LastSelector    map[string]string
		Findings        map[string]finding
		Measured        map[string]string
		Cursor          string
	}

	check struct {
		Series    string
		Metric    string
		Base      string
		Candidate string
		Reference string
		Limits    threshold `json:",omitzero"`
		Recover   bool
	}

	evidence struct {
		At              time.Time
		Percent         *float64
		Series          seriesRef
		ConfirmationURL string
		Outcome         string
		Metric          string
		Reference       string
		Note            string
		Base            measurementRef
		Candidate       measurementRef
		PairEnvironment environment
		Absolute        float64
		Pairs           int
		AdjustedP       float64
		P               float64
		New             float64
		Old             float64
	}

	measurementRef struct {
		SHA         string
		RunURL      string
		Environment environment
	}

	seriesRef struct {
		Suite   string
		Module  string
		Package string
		Name    string
		Family  string
	}

	finding struct {
		Anchor   string
		Latest   evidence
		Reported evidence
	}

	product struct {
		Progress     map[string]evidence
		LastSelector map[string]string
		Role         string
		Measurement  string
		Cursor       string
		Run          string
		SHA          string
		Suite        string
		Disabled     bool
	}
)

func (e environment) cohort() string {
	e.ImageVersion = ""

	return digest(e)
}

func (s series) key() string {
	return s.Package + "#" + s.Name
}

func findingKey(row series, metric string, m *measurement) string {
	return row.key() + " " + metric + " " + digest([]string{m.Environment.cohort(), row.Method})
}

func (c check) limits(p policy, row series) threshold {
	if c.Limits.Significant > 0 {
		return c.Limits
	}
	return p.limits(row, c.Metric)
}

func (c check) key() string {
	return digest([]any{c.Series, c.Metric, c.Base, c.Candidate, c.Recover})
}

func (s *state) enqueue(req check) bool {
	key := req.key()
	if s.Evaluated[key] {
		return false
	}
	if existing, ok := s.Pending[key]; ok {
		labels := append(strings.Split(existing.Reference, ", "), strings.Split(req.Reference, ", ")...)
		slices.Sort(labels)
		existing.Reference = strings.Join(slices.Compact(labels), ", ")
		req = existing
	}
	s.Pending[key] = req
	return true
}

func (s *state) initialize() {
	if s.Evaluated == nil {
		s.Evaluated = make(map[string]bool)
	}
	if s.ComparedRelease == nil {
		s.ComparedRelease = make(map[string]string)
	}
	if s.Bootstrap == nil {
		s.Bootstrap = make(map[string]string)
	}
	if s.Previous == nil {
		s.Previous = make(map[string]string)
	}
	if s.Measured == nil {
		s.Measured = make(map[string]string)
	}
	if s.Accepted.Cohorts == nil {
		s.Accepted.Cohorts = make(map[string]map[string]string)
	}
	if s.Stable == nil {
		s.Stable = make(map[string]string)
	}
	if s.LastSelector == nil {
		s.LastSelector = make(map[string]string)
	}
	if s.Progress == nil {
		s.Progress = make(map[string]evidence)
	}
	if s.Pending == nil {
		s.Pending = make(map[string]check)
	}
	if s.Findings == nil {
		s.Findings = make(map[string]finding)
	}
}

func (r rule) matches(s series) bool {
	if r.Package != s.Package || (r.Name != "" && r.Name != s.Name) {
		return false
	}

	match, _ := path.Match(r.Family, s.Family)

	return r.Family == "" || match
}

func (p policy) limits(s series, metric string) threshold {
	limits := threshold{Warning: 10, Significant: 25, Floor: 1}
	for _, r := range p.Rules {
		if r.matches(s) && r.Critical {
			limits.Warning, limits.Significant = 5, 15
		}
	}

	for _, r := range p.Rules {
		if override, ok := r.Thresholds[metric]; ok && r.matches(s) {
			limits = override
		}
	}

	return limits
}

func loadPolicy(file string) (policy, error) {
	var p policy
	data, err := os.ReadFile(file)
	if err != nil {
		return p, err
	}

	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&p); err != nil {
		return p, err
	}

	for _, r := range p.Rules {
		_, err := path.Match(r.Family, "")
		if err != nil || r.Package == "" {
			return p, fmt.Errorf("invalid policy scope %q %q", r.Package, r.Family)
		}

		switch r.Status {
		case "":
		case "qualified":
			if !runPattern.MatchString(r.Run) {
				return p, fmt.Errorf("qualification for %s requires an exact nightly run ID", r.Package)
			}
		case "unqualified", "disabled":
			if strings.TrimSpace(r.Reason) == "" {
				return p, fmt.Errorf("%s rule for %s requires a reason", r.Status, r.Package)
			}
		default:
			return p, fmt.Errorf("unknown qualification %q", r.Status)
		}

		if r.Name != "" && (r.Status == "disabled" || r.Phase != "" || len(r.Inputs) > 0) {
			return p, fmt.Errorf("choose a package or family for disabled workloads, phases and workload inputs: %s", r.Name)
		}

		if r.InputImport != "" && len(r.Inputs) == 0 {
			return p, fmt.Errorf("input_import requires declared workload inputs for %s", r.Package)
		}

		for name, limits := range r.Thresholds {
			if !isMetric(name) || limits.Warning <= 0 || limits.Significant < limits.Warning || limits.Floor <= 0 {
				return p, fmt.Errorf("invalid threshold for %s in %s", name, r.Package)
			}
		}
	}

	if p.Epoch == "" {
		return p, fmt.Errorf("benchmark policy requires an environment epoch")
	}

	return p, nil
}

func isMetric(metric string) bool {
	for _, allowed := range metrics {
		if metric == allowed {
			return true
		}
	}

	return false
}

func digest(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}

	hash := sha256.Sum256(data)

	return hex.EncodeToString(hash[:])
}

func validSuite(suite string) bool {
	return suite == "unit" || suite == "integration"
}
