package ownership

import "runtime/debug"

// AttemptRelease isolates one release callback and preserves a panic as a cleanup error.
func AttemptRelease(release func() error) (err error) {
	returned := false

	defer func() {
		if !returned {
			err = &CleanupPanic{Payload: recover(), Stack: debug.Stack()}
		}
	}()

	err = release()
	returned = true

	return err
}
