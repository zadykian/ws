package wire

import (
	"path"
	"slices"
)

// OpWork is the operation that lists what the service runs now, for the host's root alone. It takes
// no arguments.
const OpWork = "work"

// WorkReply is work's reply. A fork command that runs on past its client is none of it: its scope
// in the fork shows that one.
type WorkReply struct {
	// Commands counts the open commands of each fork that runs any, but its jumps (Jump).
	Commands map[string]int `json:"commands"`
	// Leases are the sem runs that hold a slot or wait for one, a dropped name's too.
	Leases []Lease `json:"leases"`
	// Rounds are the review rounds that run or wait.
	Rounds []Round `json:"rounds"`
}

// Lease is a sem run: its caller, a guest's or a fork's name, or RootCaller, and its semaphore.
type Lease struct {
	Caller    string `json:"caller"`
	Semaphore string `json:"semaphore"`
	Waits     bool   `json:"waits"`
}

// Round is a review round: its pull request, as OWNER/REPO#N, and the reviewer guest.
type Round struct {
	PR    string `json:"pr"`
	Guest string `json:"guest"`
}

// RootCaller names the host's root where a reply names a caller.
const RootCaller = "root"

// ScopePrefix names the scope of each exec in a fork, ws-run-TOKEN.scope, which holds what the
// command leaves running, a detached process too.
const ScopePrefix = "ws-run-"

// Jump reports whether argv ends in the nc that carries an ssh login to a fork's own sshd, as
// "nc 127.0.0.1 22". A Mac asleep holds it open, so what the login runs in the fork is the work.
func Jump(argv []string) bool {
	if len(argv) < 3 {
		return false
	}
	nc := argv[len(argv)-3:]
	return path.Base(nc[0]) == "nc" && slices.Contains([]string{"127.0.0.1", "localhost", "::1"}, nc[1]) && nc[2] == "22"
}
