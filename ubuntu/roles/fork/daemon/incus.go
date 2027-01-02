package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// The bounds of Incus's commands: a list of 1024 forks and a copy may take a while.
const (
	listLimit   = 60 * time.Second
	copyLimit   = 10 * time.Minute
	startLimit  = 10 * time.Minute
	stopLimit   = 5 * time.Minute // the whole stop, its force included
	deleteLimit = 5 * time.Minute
	editLimit   = time.Minute
)

// stopGrace is how long a stop gives a fork's processes to end before it forces the fork. A process
// that ignores SIGTERM would hold each stop for systemd's 90 seconds.
const stopGrace = 30 * time.Second

// halt stops the instance within stopLimit, and forces a stop that failed where the instance still
// runs. On a full pool incus stop stops the instance, then fails: that forces nothing and fails.
func (s *Service) halt(ctx context.Context, name string) error {
	bounded, cancel := context.WithTimeout(ctx, stopLimit)
	defer cancel()
	_, err := incus(bounded, s.M, stopLimit, "stop", "--timeout", strconv.Itoa(int(stopGrace.Seconds())), name)
	if err == nil {
		return nil
	}
	if runs, listErr := s.in(name).Runs(bounded); listErr != nil || !runs {
		return errors.Join(err, listErr)
	}
	s.Log(fmt.Sprintf("fork: %s still runs after its stop failed, so the stop is forced: %v", name, err))
	_, forceErr := incus(bounded, s.M, stopLimit, "stop", "--force", name)
	if forceErr == nil {
		return nil
	}
	// A fork that ended between the list and the force is stopped, though Incus refuses the force.
	if runs, listErr := s.in(name).Runs(bounded); listErr != nil || runs {
		return errors.Join(err, forceErr, listErr)
	}
	s.Log(fmt.Sprintf("fork: %s stopped, though its forced stop failed: %v", name, forceErr))
	return nil
}

// in is the incus role's module on the instance, which bounds each command there and its answer.
func (s *Service) in(name string) incusrole.Exec { return incusrole.Exec{M: s.M, Name: name} }

// pushText writes text as root's read-only file at path, a fork's file by the stopped instance's
// name.
func pushText(ctx context.Context, m effect.Machine, path, text string) error {
	bounded, cancel := context.WithTimeout(ctx, editLimit)
	defer cancel()
	_, err := m.RunInput(bounded, []byte(text), "incus", "file", "push",
		"--uid", "0", "--gid", "0", "--mode", "0444", "-", path)
	return err
}

// Instance is an instance as the incus role reads incus list's output.
type Instance = incusrole.Instance

func incus(ctx context.Context, m effect.Machine, limit time.Duration, args ...string) ([]byte, error) {
	bounded, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, err := m.Run(bounded, "incus", args...)
	if err != nil {
		return out, fmt.Errorf("incus %s: %w", strings.Join(args[:min(len(args), 4)], " "), err)
	}
	return out, nil
}

// edit is the keys and the devices that a patch writes, by Incus's names of them.
type edit struct {
	Config  map[string]string            `json:"config,omitempty"`
	Devices map[string]map[string]string `json:"devices,omitempty"`
}

// patch writes e's keys and devices to the instance in one update, and keeps the rest as Incus holds
// it then. It sends no ETag, so no other write fails it, and it undoes none. A write that sends one, as
// incus config set and incus config device add, can fail beside a patch.
func patch(ctx context.Context, m effect.Machine, name string, e edit) error {
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = incus(ctx, m, editLimit, "query", "-X", "PATCH", "/1.0/instances/"+name, "-d", string(body))
	return err
}

// Instances lists every instance that Incus holds, by the incus role's list and its queries within
// listLimit, as the role sets no bound. The service is root, so it runs incus itself.
func Instances(ctx context.Context, m effect.Machine) ([]Instance, error) {
	bounded, cancel := context.WithTimeout(ctx, listLimit)
	defer cancel()
	return incusrole.Instances(bounded, m)
}

// initOf is the incus role's Init within listLimit, as the role sets no bound.
func initOf(ctx context.Context, m effect.Machine, name string) (int, error) {
	bounded, cancel := context.WithTimeout(ctx, listLimit)
	defer cancel()
	return incusrole.Init(bounded, m, name)
}
