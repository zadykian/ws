// Package seward names the files of seward's keys on the Mac, each below the user's home as
// ~/.ssh/NAME. They are the signing key and the agent's socket.
package seward

// SignPub is the .pub of the key that git signs with, and Socket the agent that holds it.
const (
	SignPub = "~/.ssh/ws-sign.pub"
	Socket  = "~/.ssh/seward.sock"
)
