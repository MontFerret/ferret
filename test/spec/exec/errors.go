package exec

import "github.com/MontFerret/ferret/v2/pkg/diagnostics"

type ExpectedRuntimeError struct {
	Kind        diagnostics.Kind
	Message     string
	Note        string
	Format      string
	Contains    []string
	NotContains []string
}
