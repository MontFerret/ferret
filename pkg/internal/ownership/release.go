package ownership

import "runtime/debug"

func attemptRelease(release func() error) (err error) {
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
