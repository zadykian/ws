package notify

import "time"

// FixTimeout sets the timeout of the default client, and returns the function that restores it.
func FixTimeout(d time.Duration) func() {
	old := timeout
	timeout = d
	return func() { timeout = old }
}
