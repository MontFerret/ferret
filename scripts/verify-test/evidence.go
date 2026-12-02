package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type (
	testEvent struct {
		Action  string
		Package string
		Test    string
		Output  string
	}

	testID struct {
		pkg  string
		name string
	}

	testEvidence struct {
		runs        map[testID]string
		parents     map[testID]bool
		selection   string
		buildFailed bool
		testFailed  bool
	}
)

func newTestEvidence(selection string) testEvidence {
	return testEvidence{
		selection: selection,
		runs:      make(map[testID]string),
		parents:   make(map[testID]bool),
	}
}

func (e *testEvidence) read(output io.Reader, log io.Writer) error {
	reader := bufio.NewReader(output)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) != 0 {
			var event testEvent
			if json.Unmarshal(line, &event) == nil && event.Action != "" {
				e.record(event)
				fmt.Fprint(log, event.Output)
			} else {
				log.Write(line)
			}
		}

		if err == io.EOF {
			return nil
		}

		if err != nil {
			return err
		}
	}
}

func (e *testEvidence) record(event testEvent) {
	if event.Action == "build-fail" {
		e.buildFailed = true
	}

	if event.Action == "fail" && event.Test != "" {
		e.testFailed = true
	}

	// Go runs ancestor tests to discover a requested subtest. The ancestor's
	// result alone gives no evidence that the requested subtest ran.
	if event.Test != e.selection && !strings.HasPrefix(event.Test, e.selection+"/") {
		return
	}

	id := testID{pkg: event.Package, name: event.Test}
	switch event.Action {
	case "run":
		e.runs[id] = event.Action

		for parent := id.name; ; {
			index := strings.LastIndexByte(parent, '/')
			if index < 0 {
				break
			}

			parent = parent[:index]
			e.parents[testID{pkg: id.pkg, name: parent}] = true
		}
	case "pass", "skip", "fail":
		if e.runs[id] == "run" {
			e.runs[id] = event.Action
		}
	}
}

func (e *testEvidence) leaves() (passed, skipped int, complete bool) {
	for id, result := range e.runs {
		if result != "pass" && result != "skip" {
			return 0, 0, false
		}

		if e.runs[testID{pkg: id.pkg, name: e.selection}] == "" || e.hasSkippedAncestor(id) {
			continue
		}

		if result == "skip" {
			skipped++
		} else if !e.parents[id] {
			passed++
		}
	}

	return passed, skipped, true
}

func (e *testEvidence) hasSkippedAncestor(id testID) bool {
	for {
		index := strings.LastIndexByte(id.name, '/')
		if index < len(e.selection) {
			return false
		}
		id.name = id.name[:index]
		if e.runs[id] == "skip" {
			return true
		}
	}
}

func (e *testEvidence) failure() string {
	switch {
	case e.buildFailed:
		return "Go build failed"
	case e.testFailed:
		return "named test failed"
	default:
		return "Go test command failed"
	}
}
