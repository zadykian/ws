package host

import "testing"

// forkReview holds checks 19 and 26 of the real machine's forks: many forks at once, then a full
// pool. The review rounds' refusals run beside review's fork, as they need the reviewer guest.
func forkReview(t *testing.T) {
	manyForks(t)
	poolFull(t)
}
