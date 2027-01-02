// Package work tells what a machine runs that an upgrade, a reboot or a new ws would cut. That is
// claude, what a login session or a Rex pane runs besides its shell, and what the fork service runs.
package work

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// serviceLimit bounds the fork service's answer, which it gives from its own memory.
const serviceLimit = 30 * time.Second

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

// Host probes the host, with every guest and fork of it. The host's /proc holds the processes of
// each, told apart by their cgroups. So the probe waits on no guest that hangs. socket is the host's
// own of the fork service.
func Host(ctx context.Context, m effect.Machine, socket string) Report {
	items, err := processWork(m)
	more, serviceErr := serviceWork(ctx, socket)
	return Report{Items: append(items, more...), Err: errors.Join(err, serviceErr)}
}

// Guest probes the guest, or the fork, that ws runs in, by its processes alone. They hold the
// clients of its sem runs and the scopes of a fork's commands.
func Guest(m effect.Machine) Report {
	items, err := processWork(m)
	return Report{Items: items, Err: err}
}

// GuestOnHost probes one guest of the host, whose init has the pid there. The guest's cgroup may bear
// another name than the guest, even that of a fork, so init's tells the guest's processes.
func GuestOnHost(ctx context.Context, m effect.Machine, socket, name string, init int) Report {
	under, err := cgroupOf(m, name, init)
	if err != nil {
		return Report{Err: err}
	}
	items, err := processWork(m)
	more, serviceErr := serviceWork(ctx, socket)
	r := Report{Items: under.items(items), Err: errors.Join(err, serviceErr)}
	for _, i := range more {
		if i.Machine == name {
			r.Items = append(r.Items, i)
		}
	}
	return r
}

// instance is a guest or a fork of the host by its own name, and by the one that its cgroup bears.
type instance struct{ name, cgroup string }

// cgroupOf reads the instance's cgroup from its init, whose pid on the host is init.
func cgroupOf(m effect.Machine, name string, init int) (instance, error) {
	text, err := m.ReadFile(fmt.Sprintf("/proc/%d/cgroup", init))
	if err != nil {
		return instance{}, fmt.Errorf("find the processes of %s: %w", name, err)
	}
	cgroup, _ := locate(string(text))
	if cgroup == "" {
		return instance{}, fmt.Errorf("find the processes of %s: the cgroup of its init names no instance", name)
	}
	return instance{name: name, cgroup: cgroup}, nil
}

// items returns those of the instance's own processes, under its own name.
func (i instance) items(all []Item) []Item {
	var out []Item
	for _, item := range all {
		if item.Machine == wire.Printable(i.cgroup) {
			out = append(out, Item{Machine: i.name, What: item.What})
		}
	}
	return out
}

// Upkeep names what keeps up the machine, or a guest or fork of the host, and is no work. A reboot would
// still cut it: a package half installed, or a setup of the host that systemd runs.
func Upkeep(m effect.Machine) Report {
	t, err := readTable(m)
	if err != nil {
		return Report{Err: fmt.Errorf("read the processes: %w", err)}
	}
	var out []Item
	for _, p := range t.sorted() {
		if does := p.upkeep(); does != "" {
			out = append(out, Item{Machine: wire.Printable(p.machine), What: fmt.Sprintf("%s, pid %d, %s", wire.Printable(p.name), p.pid, does)})
		}
	}
	return Report{Items: out}
}

// UpkeepOnHost is the Upkeep of one guest or fork of the host, whose init has the pid there.
func UpkeepOnHost(m effect.Machine, name string, init int) Report {
	under, err := cgroupOf(m, name, init)
	if err != nil {
		return Report{Err: err}
	}
	r := Upkeep(m)
	return Report{Items: under.items(r.Items), Err: r.Err}
}

// upkeep says what the process keeps up, or nothing.
func (p *process) upkeep() string {
	switch {
	case strings.Contains(p.cgroup, "/apt-daily"), p.base() == "dpkg":
		return "changes packages"
	case strings.Contains(p.cgroup, "/ws-secrets-fetch.service"):
		return "in the secrets' fetch, which may set the host up"
	case strings.Contains(p.cgroup, "/ws-first-setup.service"):
		return "in the host's first setup"
	}
	return ""
}

// serviceWork returns what the fork service runs. A host with no socket runs no service, as before
// its first setup, and so none of its work.
func serviceWork(ctx context.Context, socket string) ([]Item, error) {
	ctx, cancel := context.WithTimeout(ctx, serviceLimit)
	defer cancel()
	reply, err := client.Work(ctx, socket)
	if errors.Is(err, client.ErrNoHandle) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ask the fork service what it runs: %w", err)
	}
	var out []Item
	for _, fork := range slices.Sorted(maps.Keys(reply.Commands)) {
		what := "an open command of the fork service"
		if n := reply.Commands[fork]; n > 1 {
			what = fmt.Sprintf("%d open commands of the fork service", n)
		}
		out = append(out, Item{Machine: fork, What: what})
	}
	for _, l := range reply.Leases {
		what := "a sem run that holds " + l.Semaphore
		if l.Waits {
			what = "a sem run that waits for " + l.Semaphore
		}
		if l.Caller == wire.RootCaller {
			l.Caller = ""
		}
		out = append(out, Item{Machine: l.Caller, What: what})
	}
	for _, r := range reply.Rounds {
		out = append(out, Item{Machine: r.Guest, What: "the review round of " + r.PR})
	}
	return out, nil
}
