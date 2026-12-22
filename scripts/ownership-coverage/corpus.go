package main

import (
	"fmt"
	"strings"
)

const (
	vmPackage          = "github.com/MontFerret/ferret/v2/pkg/vm"
	integrationPackage = "github.com/MontFerret/ferret/v2/test/integration/vm"
)

type (
	testKey struct {
		pkg, name string
	}

	expectation struct {
		key                      testKey
		id, variant, route, duty string
	}
)

// The contract supplies the cases. Neither passing tests nor observed logs
// define the denominator. A missing package still has all of its rows.
func corpus() []expectation {
	var cases []expectation
	add := func(id, path, route, duty string, formats ...string) {
		pkg := vmPackage
		if path == "TestManagedRetryHandoff" {
			pkg = integrationPackage
		}

		if len(formats) == 0 {
			formats = []string{""}
		}

		for _, level := range []string{"none", "basic", "full"} {
			for _, policy := range []string{"recover", "propagate"} {
				for _, format := range formats {
					variant := level + "/" + policy + format
					name := strings.Replace(path, "{mode}", variant, 1)
					if name == path {
						name += "/" + variant
					}

					cases = append(cases, expectation{testKey{pkg, name}, id, variant, route, duty})
				}
			}
		}
	}

	add("X3a.handoff", "TestManagedRetryHandoff", "managed", "published")
	formats := []string{"/direct", "/json", "/msgpack"}
	const marker = "TestManagedTraversalCompilerMarkers/"
	add("X3b.source", marker+"source", "managed", "borrowed", formats...)
	add("X3b.projection", marker+"projection", "legacy", "iterator", formats...)
	add("X3b.ordinary", marker+"ordinary", "legacy", "iterator", formats...)

	for _, loan := range []string{"undeclared", "declared"} {
		add("X3b.count+loop."+loan, "TestManagedTraversalLoansAtCapacity/{mode}/"+loan, "managed", "borrowed")
	}

	for _, caller := range []string{"deadline", "cancel", "live"} {
		for _, path := range []string{"silent", "queued", "empty", "panic"} {
			duty := "private"
			if path == "queued" || path == "empty" {
				duty = "borrowed"
			}

			add("X3c.single."+caller+"."+path, "TestManagedWaitSingleReaderPropagation/"+caller+"/"+path, "managed", duty)
		}
	}

	for _, group := range []string{"ANY", "ALL"} {
		for _, path := range []string{"blocked", "queued", "empty"} {
			add("X3c."+group+"."+path, "TestManagedWaitGroupDeadlinePropagation/"+group+"/"+path, "managed", "borrowed")
		}
	}

	const overlap = "TestManagedConstructionOverlap/"
	add("X3d.overlap", overlap+"managed", "managed", "published")
	add("X3d.refusal", overlap+"refused", "managed", "refused")
	add("X3d.plain", overlap+"plain", "managed", "plain")
	add("X3d.native", overlap+"native", "managed", "plain")
	add("X3d.append", overlap+"failed", "managed", "rollback")
	for _, arg := range []string{"@bad", "@sources", "@src"} {
		add("X3d.merge."+arg, "TestManagedConstructionMergeDiagnostics/"+arg, "managed", "rollback")
	}

	add("X3e.udf-retry", "TestManagedUDFRetry", "managed", "private")
	for _, call := range []string{"host", "udf"} {
		for _, clause := range []string{"WHEN", "TRIGGER"} {
			add("X3e.wait."+call+"."+clause, "TestManagedUDFWaitCleanup/"+call+"/"+clause, "managed", "private")
		}
	}

	return cases
}

// Pin both identities and the size independently of case generation. Run
// this guard in the command too, even if nobody ran the checker tests.
func validateCorpus(cases []expectation) error {
	keys := make(map[testKey]bool)
	variants := make(map[string]bool)
	ids := make(map[string]bool)
	legacy := 0
	for _, c := range cases {
		name := c.id + "/" + c.variant
		if keys[c.key] || variants[name] {
			return fmt.Errorf("duplicate test %s or variant %s", c.key.name, name)
		}

		keys[c.key], variants[name], ids[c.id] = true, true, true
		exception := c.id == "X3b.projection" || c.id == "X3b.ordinary"
		if exception != (c.route == "legacy") {
			return fmt.Errorf("incorrect legacy exception for %s", name)
		}

		if exception {
			legacy++
		}
	}

	if len(ids) != 37 || len(cases) != 258 || legacy != 36 {
		return fmt.Errorf("cases=%d variants=%d legacy=%d, want 37/258/36", len(ids), len(cases), legacy)
	}

	return nil
}
