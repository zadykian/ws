// Package work tells what a machine runs that an upgrade, a reboot or a new ws would cut: claude,
// what a login session or a Rex pane runs besides its shell, and what the fork service runs. A
// caller that would cut it waits until the machine is idle.
package work

import "github.com/zadykian/ws/engine/core/effect"

// Item is one piece of work.
type Item struct {
	// Machine is the guest's or the fork's name, empty for the machine that ws runs on.
	Machine string
	// What names the work. It holds a program's name and never its arguments, which may hold a
	// secret.
	What string
}

func (i Item) String() string {
	if i.Machine == "" {
		return "this machine: " + i.What
	}
	return i.Machine + ": " + i.What
}

// Report is what a probe found.
type Report struct {
	Items []Item
	// Err is the reads that failed. A machine that did not read counts as busy, and its fault to
	// mend stands apart from the work.
	Err error
}

// Guest probes the guest, or the fork, that ws runs in, by its processes alone: the clients of its
// sem runs and the scopes of a fork's commands are among them.
func Guest(m effect.Machine) Report {
	items, err := processWork(m)
	return Report{Items: items, Err: err}
}
