package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// endless is more lists than a pass of any case here makes: liveIncus fails the next one.
const endless = 10

// liveIncus is a machine whose Incus keeps the instances' devices. The running a binds the root of a
// device that it takes where the host holds that root mounted, as Incus does.
type liveIncus struct {
	*effecttest.Machine
	mu      sync.Mutex
	all     []Instance
	mounted map[string]bool
	shown   map[string]bool
	// patching runs before a patch of devices, with its count from 1.
	patching func(n int)
	patches  int
	// bad are the devices that no instance can bind.
	bad []string
}

func (l *liveIncus) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := l.Machine.Run(ctx, name, args...)
	if err != nil || len(out) > 0 {
		return out, err
	}
	words := append([]string{name}, args...)
	if strings.Join(words[:min(len(words), 4)], " ") == "incus query -X PATCH" {
		if l.patches++; l.patching != nil {
			l.patching(l.patches)
		}
		var body edit
		if err := json.Unmarshal([]byte(args[5]), &body); err != nil {
			return nil, err
		}
		return nil, l.take(path.Base(args[3]), body.Devices)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	switch words[0] + " " + words[1] {
	case "mount -t":
		l.mounted[path.Base(args[3])] = true
	case "umount " + args[0]:
		delete(l.mounted, path.Base(args[0]))
	case "incus list":
		if len(callsWith(l.Calls, "run "+listCommand)) > endless {
			return nil, errors.New("the pass does not end")
		}
		return json.Marshal(l.all)
	case "incus config":
		devs := l.devices(args[3])
		for _, dev := range args[4:] {
			if _, held := devs[dev]; !held {
				return nil, fmt.Errorf("device %q doesn't exist", dev)
			}
		}
		for _, dev := range args[4:] {
			l.see(args[3], devs[dev], false)
			delete(devs, dev)
		}
	}
	return nil, nil
}

// take gives the instance the devices, all or none.
func (l *liveIncus) take(instance string, devs map[string]map[string]string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for dev := range devs {
		if slices.Contains(l.bad, dev) {
			return fmt.Errorf("failed to start device %q", dev)
		}
	}
	for dev, keys := range devs {
		l.devices(instance)[dev] = keys
		l.see(instance, keys, true)
	}
	return nil
}

func (l *liveIncus) devices(instance string) map[string]map[string]string {
	return l.all[slices.IndexFunc(l.all, func(i Instance) bool { return i.Name == instance })].Devices
}

// see writes what a shows of the forks' roots once a device came or went.
func (l *liveIncus) see(instance string, keys map[string]string, came bool) {
	if instance != "a" {
		return
	}
	fork := path.Base(keys["path"])
	l.shown[fork] = came && l.mounted[fork]
	aShows(l.Machine, l.seen()...)
}

func (l *liveIncus) seen() []string {
	var out []string
	for fork, shows := range l.shown {
		if shows {
			out = append(out, fork)
		}
	}
	slices.Sort(out)
	return out
}

// numbered lists and returns a's stopped fork a-N, with the id 900100+N.
func (l *liveIncus) numbered(n int) Fork {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := Fork{Name: fmt.Sprintf("a-%d", n), ID: 900100 + n, Parent: "a"}
	l.all = append(l.all, Instance{Name: f.Name, Status: "Stopped", Devices: map[string]map[string]string{},
		Config: map[string]string{KeyID: fmt.Sprint(f.ID), KeyParent: "a", KeyBorn: "2026-12-05T08:00:00Z"}})
	return f
}

// startedGuest is a host whose Incus has just started a with no mount on the host: a holds the
// device of each of its n forks and shows no root. It returns the forks too.
func startedGuest(t *testing.T, n int) (*liveIncus, Part, []Fork) {
	svc, m, _ := lifecycleHost(t)
	l := &liveIncus{Machine: m.Machine, all: []Instance{guestA()}, mounted: map[string]bool{}, shown: map[string]bool{}}
	for _, start := range []string{"incus ", "mount ", "umount ", "rmdir "} {
		m.Starts[start] = effecttest.Result{}
	}
	delete(m.Results, listCommand)
	m.Results["incus storage get ws zfs.pool_name"] = effecttest.Result{Out: []byte("ws\n")}
	m.Files[mountinfo] = []byte{}
	m.Dirs[forksDir] = 0o700
	initAt(m.Machine, "a", aPID)
	aShows(m.Machine)
	svc.M = l
	var forks []Fork
	for i := range n {
		f := l.numbered(i + 1)
		l.all[0].Devices[deviceName(f.ID)] = deviceKeys(f.Name)
		m.Dirs[mountDir(f.Name)] = 0o755
		forks = append(forks, f)
	}
	part := mountsPart(svc)
	svc.Parts = []Part{part}
	return l, part, forks
}
