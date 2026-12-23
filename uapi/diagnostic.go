package uapi

import (
	"github.com/MontFerret/api"
	apidiagnostics "github.com/MontFerret/api/diagnostics"
	ferretdiagnostics "github.com/MontFerret/ferret/v2/pkg/diagnostics"
)

// A VM can attach a caller trace while retaining the original cause tree.
// Project the view in place and deduplicate by the original pointer.
type diagnosticView interface {
	DiagnosticViews(func(*ferretdiagnostics.Diagnostic, *ferretdiagnostics.Diagnostic) bool)
}

func wrapDiagnosticError(err error) error {
	if err == nil {
		return nil
	}

	// The original and its typed view can both precede the wrapper that
	// relates them. Record tree order now and emit once aliases are known.
	type entry struct {
		native   *ferretdiagnostics.Diagnostic
		portable apidiagnostics.Diagnostics
	}

	var ordered []entry
	seen := make(map[*ferretdiagnostics.Diagnostic]bool)
	aliases := make(map[*ferretdiagnostics.Diagnostic]*ferretdiagnostics.Diagnostic)

	var visit func(error)
	visit = func(current error) {
		if current == nil {
			return
		}

		// Revisit the original tree rather than counting both an earlier
		// projection and the diagnostics from which it was constructed.
		if projected, ok := current.(*diagnosticError); ok {
			visit(projected.cause)

			return
		}

		if portable, ok := current.(apidiagnostics.Diagnostics); ok {
			ordered = append(ordered, entry{portable: portable})

			return
		}

		if local, ok := current.(diagnosticView); ok {
			// A shared ancestor can already be in seen. Register the
			// aliases here before descending into its original causes.
			for original, view := range local.DiagnosticViews {
				if first := aliases[original]; first != nil {
					aliases[view] = first
				} else {
					aliases[original] = view
				}
			}
		}

		// Inspect this node only: errors.As would select the first descendant
		// and hide later branches or change diagnostic ordering.
		if diagnostic, ok := current.(*ferretdiagnostics.Diagnostic); ok { //nolint:errorlint // Explicit error-tree traversal requires a node-local assertion.
			if diagnostic == nil || seen[diagnostic] {
				return
			}

			seen[diagnostic] = true
			ordered = append(ordered, entry{native: diagnostic})
		}

		switch current := current.(type) { //nolint:errorlint // Traverse immediate children in their original order.
		case interface{ Unwrap() []error }:
			for _, child := range current.Unwrap() {
				visit(child)
			}
		case interface{ Unwrap() error }:
			visit(current.Unwrap())
		}
	}

	visit(err)

	if len(seen) == 0 {
		return err
	}

	clear(seen)
	values := make(apidiagnostics.Diagnostics, 0, len(ordered))
	for _, item := range ordered {
		d := item.native
		if d == nil {
			values = append(values, item.portable...)

			continue
		}

		if local := aliases[d]; local != nil {
			d = local
		}

		if !seen[d] {
			seen[d] = true
			values = append(values, convertDiagnostic(d))
		}
	}

	return newDiagnosticError(err, values)
}

func convertDiagnostic(value *ferretdiagnostics.Diagnostic) apidiagnostics.Diagnostic {
	result := apidiagnostics.Diagnostic{
		Source:  api.NewSource(value.Source.Name(), value.Source.Content()),
		Kind:    apidiagnostics.Kind(value.Kind.String()),
		Message: value.Message, Hint: value.Hint, Note: value.Note,
		Annotations: make([]apidiagnostics.Annotation, len(value.Spans)),
	}

	for index, span := range value.Spans {
		result.Annotations[index] = apidiagnostics.Annotation{
			Range: value.Source.RangeAt(span.Span), Message: span.Label, Primary: span.Main,
		}
	}

	return result
}
