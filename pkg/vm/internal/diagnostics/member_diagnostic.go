package diagnostics

import "errors"

type structuredRuntimeDiagnostic interface {
	Label() string
	Note() string
	Hint() string
}

func runtimeDiagnosticDetails(err error) (structuredRuntimeDiagnostic, bool) {
	if accessErr, ok := errors.AsType[*MemberAccessError](err); ok {
		return accessErr, true
	}

	if mutationErr, ok := errors.AsType[*MemberMutationError](err); ok {
		return mutationErr, true
	}

	if deletionErr, ok := errors.AsType[*MemberDeletionError](err); ok {
		return deletionErr, true
	}

	return nil, false
}
