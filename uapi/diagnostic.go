package uapi

import (
	"github.com/MontFerret/api"
	apidiagnostics "github.com/MontFerret/api/diagnostics"
	ferretdiagnostics "github.com/MontFerret/ferret/v2/pkg/diagnostics"
)

// A VM can attach a caller trace while retaining the original cause tree.
// Project the view in place and deduplicate by the original pointer.
type diagnosticView interface {
	DiagnosticView(*ferretdiagnostics.Diagnostic) *ferretdiagnostics.Diagnostic
}

func wrapDiagnosticError(err error) error {
	if err == nil {
		return nil
	}

	var values apidiagnostics.Diagnostics
	var nativeFound bool
	seen := make(map[*ferretdiagnostics.Diagnostic]struct{})

	var visit func(error, diagnosticView)
	visit = func(current error, view diagnosticView) {
		if current == nil {
			return
		}

		// Revisit the original tree rather than counting both an earlier
		// projection and the diagnostics from which it was constructed.
		if projected, ok := current.(*diagnosticError); ok {
			visit(projected.cause, view)

			return
		}

		if portable, ok := current.(apidiagnostics.Diagnostics); ok {
			values = append(values, portable...)

			return
		}

		if local, ok := current.(diagnosticView); ok {
			view = local
		}

		// Inspect this node only: errors.As would select the first descendant
		// and hide later branches or change diagnostic ordering.
		if diagnostic, ok := current.(*ferretdiagnostics.Diagnostic); ok { //nolint:errorlint // Explicit error-tree traversal requires a node-local assertion.
			if diagnostic == nil {
				return
			}

			if _, exists := seen[diagnostic]; exists {
				return
			}

			seen[diagnostic] = struct{}{}
			if view != nil {
				if local := view.DiagnosticView(diagnostic); local != nil {
					diagnostic = local
				}
			}

			nativeFound = true
			values = append(values, convertDiagnostic(diagnostic))
		}

		switch current := current.(type) { //nolint:errorlint // Traverse immediate children in their original order.
		case interface{ Unwrap() []error }:
			for _, child := range current.Unwrap() {
				visit(child, view)
			}
		case interface{ Unwrap() error }:
			visit(current.Unwrap(), view)
		}
	}

	visit(err, nil)

	if !nativeFound {
		return err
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
