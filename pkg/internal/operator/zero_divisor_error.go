package operator

// ZeroDivisorError identifies a single arithmetic failure by both its broad
// category and its specific operation. Both remain visible through Unwrap.
type ZeroDivisorError struct {
	Category  error
	Operation error
}

func (e *ZeroDivisorError) Error() string {
	return e.Category.Error() + ": " + e.Operation.Error()
}

func (e *ZeroDivisorError) Unwrap() []error {
	return []error{e.Category, e.Operation}
}
