package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

const (
	// StoppedFile lists what an upgrade of Docker stopped and has yet to start, the oldest first. A line
	// holds an ID and a name, then leftDown where After could not start it. It outlasts a power cut.
	StoppedFile = "/var/lib/ws/docker-stopped"
	leftDown    = "left-down"
	// service is the daemon's unit.
	service = "docker.service"
	// socket names this machine's daemon, whatever context root's docker uses.
	socket = "unix:///run/docker.sock"
	// stopLimit bounds the stop of the containers, each of which ends within its own timeout, 10 s by
	// default. answerLimit bounds the reads and the start. A daemon that hangs then lets go of apt.
	stopLimit   = 10 * time.Minute
	answerLimit = 2 * time.Minute
)

// Upgrade keeps the machine's containers whole through an upgrade of Docker. live-restore carries a
// running one past a patch release alone, and Docker's repository crosses its minor releases too.
type Upgrade struct {
	M effect.Machine
	U effect.Units
	// Out gets a line for each act.
	Out io.Writer
	// Side is "host" or "guest", as in the command that starts the containers by hand.
	Side string
}

// container is one of Docker's. left marks one that After could not start.
type container struct {
	id, name string
	left     bool
}

// Before reads apt's plan of a run of dpkg and stops each running container where the plan restarts
// Docker or containerd. An error holds that run back, with the containers started again. The end of
// ctx waits for the stop, which the daemon finishes anyway, as a start amid it would do nothing.
func (u Upgrade) Before(ctx context.Context, plan string) error {
	due, err := restartsDocker(plan)
	if err != nil || !due {
		return err
	}
	reads, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()
	// The daemon's socket would start one that is down, and then nothing can stop a container.
	if state, err := u.U.State(reads, service); err != nil || !state.Active {
		return err
	}
	running, removed, err := u.running(reads)
	if err != nil {
		// A container that ended between the two reads fails the second.
		running, removed, err = u.running(reads)
	}
	if err != nil {
		return fmt.Errorf("the upgrade of Docker waits, as its containers do not read: %w", err)
	}
	if len(removed) > 0 {
		u.say("left running, as docker run --rm deletes one that stops: %s", names(removed))
	}
	if len(running) == 0 {
		return nil
	}
	kept, err := u.stopped()
	if err != nil {
		return err
	}
	kept = slices.DeleteFunc(kept, func(c container) bool { return slices.Contains(ids(running), c.id) })
	if err := u.keep(append(kept, running...)); err != nil {
		return err
	}
	u.say("stopping for Docker's upgrade: %s", names(running))
	_, err = u.docker(context.WithoutCancel(ctx), stopLimit, append([]string{"stop"}, ids(running)...)...)
	if err == nil {
		err = context.Cause(ctx)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("the upgrade of Docker waits, as its containers did not all stop: %w", err), u.After(ctx))
	}
	return nil
}

// After starts what Before stopped, less what was removed since. What does not start, or waits for a
// Docker that is down, stays listed as left down for the next run. That is a line and no error: apt's
// own work is done, and an error would end the night's other upgrades. The end of ctx cuts nothing.
func (u Upgrade) After(ctx context.Context) error {
	kept, err := u.stopped()
	if err != nil || len(kept) == 0 {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	there, err := u.all(ctx)
	if err != nil {
		return u.leave(kept, err)
	}
	kept = slices.DeleteFunc(kept, func(c container) bool { return !slices.Contains(there, c.id) })
	if len(kept) == 0 {
		return u.clear(ctx)
	}
	// docker start prints the ID of each one that started, and goes on past one that did not.
	out, failed := u.docker(ctx, answerLimit, append([]string{"start"}, ids(kept)...)...)
	if failed != nil {
		started := strings.Fields(string(out))
		left := slices.DeleteFunc(kept, func(c container) bool { return slices.Contains(started, c.id) })
		return u.leave(left, failed)
	}
	err = u.clear(ctx)
	u.say("started again: %s", names(kept))
	return err
}

// leave keeps cs as left down, and says why and how to start them.
func (u Upgrade) leave(cs []container, why error) error {
	for i := range cs {
		cs[i].left = true
	}
	err := u.keep(cs)
	u.say("left down after Docker's upgrade: %s: %v\nOnce that is mended, run: ws ubuntu %s docker upgrade after", names(cs), why, u.Side)
	return err
}

func (u Upgrade) say(format string, a ...any) { _, _ = fmt.Fprintf(u.Out, format+"\n", a...) }

// restartsDocker reads what apt gives a hook of DPkg::Pre-Install-Pkgs at version 3: its settings, an
// empty line, then a line a package. That starts with the name and the version installed, "-" for none.
// A dry run runs the hooks too, and restarts nothing.
func restartsDocker(plan string) (bool, error) {
	settings, packages, whole := strings.Cut(plan, "\n\n")
	if !whole || !strings.HasPrefix(settings, "VERSION 3\n") {
		return false, errors.New("standard input holds no plan of apt's of version 3: apt's hook alone runs this")
	}
	for line := range strings.Lines(settings) {
		if name, value, _ := strings.Cut(strings.TrimSpace(line), "="); strings.EqualFold(name, "Debug::pkgDPkgPM") {
			if slices.Contains([]string{"1", "true", "yes"}, value) {
				return false, nil
			}
		}
	}
	for line := range strings.Lines(packages) {
		f := strings.Fields(line)
		if len(f) > 1 && (f[0] == "docker-ce" || f[0] == "containerd.io") && f[1] != "-" && f[len(f)-1] != "**REMOVE**" {
			return true, nil
		}
	}
	return false, nil
}

// running returns the containers that run, the oldest first, as one may use another's network. Those of
// docker run --rm come apart, as their stop deletes them. A paused one is in neither.
func (u Upgrade) running(ctx context.Context) (stays, removed []container, err error) {
	out, err := u.docker(ctx, answerLimit, "ps", "--quiet", "--no-trunc", "--filter", "status=running", "--filter", "status=restarting")
	if err != nil {
		return nil, nil, err
	}
	newest := strings.Fields(string(out))
	if len(newest) == 0 {
		return nil, nil, nil
	}
	slices.Reverse(newest)
	out, err = u.docker(ctx, answerLimit, append([]string{"container", "inspect", "--format", "{{.HostConfig.AutoRemove}} {{.Id}} {{.Name}}"}, newest...)...)
	if err != nil {
		return nil, nil, err
	}
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) != 3 {
			return nil, nil, fmt.Errorf("docker container inspect says %q", line)
		}
		if c := (container{id: f[1], name: strings.TrimPrefix(f[2], "/")}); f[0] == "true" {
			removed = append(removed, c)
		} else {
			stays = append(stays, c)
		}
	}
	return stays, removed, nil
}

// all returns the ID of each container, stopped ones too. A daemon that is down is an error, as the
// read would start it by its socket.
func (u Upgrade) all(ctx context.Context) ([]string, error) {
	bounded, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()
	state, err := u.U.State(bounded, service)
	if err != nil {
		return nil, err
	}
	if !state.Active {
		return nil, fmt.Errorf("%s is down", service)
	}
	out, err := u.docker(bounded, answerLimit, "ps", "--all", "--quiet", "--no-trunc")
	return strings.Fields(string(out)), err
}

// docker runs in a process group of its own, so that a Ctrl-C at apt's terminal ends ws's ctx alone.
func (u Upgrade) docker(ctx context.Context, limit time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	return u.M.RunGroup(ctx, "docker", append([]string{"--host", socket}, args...)...)
}

// stopped reads StoppedFile. A missing one holds none.
func (u Upgrade) stopped() ([]container, error) {
	text, err := u.M.ReadFile(StoppedFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return listed(text), nil
}

// LeftDown returns the name of each container that the text of a StoppedFile lists as left down.
func LeftDown(text []byte) []string {
	var left []string
	for _, c := range listed(text) {
		if c.left {
			left = append(left, c.name)
		}
	}
	return left
}

func listed(text []byte) []container {
	var cs []container
	for line := range strings.Lines(string(text)) {
		if f := strings.Fields(line); len(f) > 1 {
			cs = append(cs, container{id: f[0], name: f[1], left: len(f) > 2 && f[2] == leftDown})
		}
	}
	return cs
}

func (u Upgrade) keep(cs []container) error {
	dir := path.Dir(StoppedFile)
	if _, err := u.M.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		if err := u.M.Mkdir(dir, 0o755); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	var text strings.Builder
	for _, c := range cs {
		line := c.id + " " + c.name
		if c.left {
			line += " " + leftDown
		}
		text.WriteString(line + "\n")
	}
	return u.M.WriteAtomic(StoppedFile, []byte(text.String()), effect.Attrs{Mode: 0o644})
}

func (u Upgrade) clear(ctx context.Context) error {
	_, err := u.M.RunRoot(ctx, "rm", "-rf", "--", StoppedFile)
	return err
}

func ids(cs []container) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.id)
	}
	return out
}

func names(cs []container) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.name)
	}
	return strings.Join(out, ", ")
}
