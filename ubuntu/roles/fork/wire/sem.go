package wire

import "time"

// The operations of the semaphores. sem.run takes a slot of a name and holds it while its
// connection is open. sem.list shows every name's holders and waiters.
const (
	OpSemRun  = "sem.run"
	OpSemList = "sem.list"
)

// TypeGranted is the frame of sem.run that says the caller holds a slot. It carries no payload. The
// slot is held until the connection closes, from either end.
const TypeGranted Type = 0x20

// SemRunRequest is sem.run's arguments: the semaphore's name, as WS_FORKS_SEMAPHORES gives it.
type SemRunRequest struct {
	Name string `json:"name"`
}

// SemListReply is sem.list's reply: each semaphore, by name.
type SemListReply struct {
	Semaphores []Semaphore `json:"semaphores"`
}

// Semaphore is one name of WS_FORKS_SEMAPHORES: its count, the callers that hold a slot by the time
// they took it, and those that wait, first in line first.
type Semaphore struct {
	Name    string   `json:"name"`
	Count   int      `json:"count"`
	Holders []Holder `json:"holders"`
	Waiters []Holder `json:"waiters"`
}

// Holder is a caller of a semaphore, a guest's or a fork's name, and since when it holds its slot
// or waits for one.
type Holder struct {
	Caller string    `json:"caller"`
	Since  time.Time `json:"since"`
}
