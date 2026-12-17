package ownership

import (
	"errors"
	"fmt"
)

var (
	ErrInvalid     = errors.New("invalid acquisition")
	ErrOwned       = errors.New("acquisition owned by another authority")
	ErrSettled     = errors.New("acquisition already settled")
	ErrUnavailable = errors.New("ownership authority unavailable")
	ErrMissing     = fmt.Errorf("missing authority: %w", ErrUnavailable)
	ErrExpired     = fmt.Errorf("expired authority: %w", ErrUnavailable)
	ErrBusy        = errors.New("resource operation in progress")
	ErrLimit       = errors.New("acquisition limit exhausted")
	ErrCapacity    = errors.New("acquisition capacity must be positive")
)

// Join preserves a single occurrence exactly, including an aggregate supplied
// by the caller. Multiple occurrences retain their order and multiplicity.
func Join(errs ...error) error {
	var first error

	for _, err := range errs {
		if err == nil {
			continue
		}

		if first != nil {
			return errors.Join(errs...)
		}

		first = err
	}

	return first
}

// CleanupPanic records the original panic and the release stack at recovery.
type CleanupPanic struct {
	Payload any
	Stack   []byte
}

func (e *CleanupPanic) Error() string {
	return fmt.Sprintf("acquisition release panicked: %v", e.Payload)
}

// Unwrap preserves the identity of an error supplied to panic.
func (e *CleanupPanic) Unwrap() error {
	err, _ := e.Payload.(error)

	return err
}
