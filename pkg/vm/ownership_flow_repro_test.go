//go:build own_x3e2_repro

package vm

import "testing"

// On abca568e the trigger failure bypasses both rethrow and retry.
// Move these cases into TestOwnershipFlowWaitHandler with the fix.
func TestOwnershipFlowShiftedCatch(t *testing.T) {
	t.Run("sort", func(t *testing.T) { checkFlowWaitHandler(t, "SORT b RETURN b") })
	t.Run("collect", func(t *testing.T) { checkFlowWaitHandler(t, "COLLECT key = b RETURN key") })
}
