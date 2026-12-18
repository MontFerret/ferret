package bootstrap

import (
	"errors"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/engine/internal/host"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/resource"
)

func rollback(err error, hooks *host.EngineHooks, resources *resource.Manager) error {
	if err == nil {
		return nil
	}

	if closeErr := release(hooks, resources); closeErr != nil {
		return errors.Join(err, closeErr)
	}

	return err
}

// release runs the eligible close hooks and then closes the owned resources.
// Both attempt every callback, so a failure in one never skips the other.
func release(hooks *host.EngineHooks, resources *resource.Manager) error {
	var hookErr error

	if hooks != nil {
		hookErr = hooks.RunClose()
	}

	resourceErr := resources.Close()

	if hookErr != nil {
		hookErr = fmt.Errorf("close hooks: %w", hookErr)
	}

	if closeErr := errors.Join(hookErr, resourceErr); closeErr != nil {
		return fmt.Errorf("close engine: %w", closeErr)
	}

	return nil
}
