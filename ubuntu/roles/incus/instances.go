package incus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// listWords list the instances by columns that need neither the state nor the snapshots, which the
// list then leaves out. Incus would run two zfs processes for the state of each stopped one.
var listWords = []string{"list", "--columns", "ns"}

// Instance is what incus list prints of an instance that ws and the fork service read.
type Instance struct {
	Name     string            `json:"name"`
	Status   string            `json:"status"`
	Profiles []string          `json:"profiles"`
	Config   map[string]string `json:"config"`
	// Devices are its own, which a fork's copy and its mounts change.
	Devices map[string]map[string]string `json:"devices"`
	// ExpandedDevices are its devices with its profiles', as a fork's NIC and its address.
	ExpandedDevices map[string]map[string]string `json:"expanded_devices"`
	// LastUsed is the time of its last start, whoever made it.
	LastUsed time.Time `json:"last_used_at"`
	// CreatedAt is the time of its create.
	CreatedAt time.Time `json:"created_at"`
	// Partial marks an entry that Incus gave in part, as it could not render the instance. The rest is
	// then the query's. Where the query failed too, the entry stays as given: the Status Error, and no
	// profile, config or device.
	Partial bool `json:"-"`
}

// holds is whether a NIC of the instance holds the address.
func (i Instance) holds(address string) bool {
	for _, dev := range i.ExpandedDevices {
		if dev["type"] == "nic" && dev["ipv4.address"] == address {
			return true
		}
	}
	return false
}

// Full is an instance with its snapshots and its state, which only a read of it alone gives.
type Full struct {
	Instance
	// Snapshots are its disk's, oldest first.
	Snapshots []Snapshot `json:"snapshots"`
	// State holds the PID on the host of a running instance's init.
	State struct {
		PID int `json:"pid"`
	} `json:"state"`
}

// Snapshot is a snapshot of an instance, by its own name.
type Snapshot struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Instances lists every instance that Incus holds, and one that is stopping as Running. An entry that
// the list gives in part is as reread reads it, so that a reader misses neither its id nor its label,
// and is marked as Partial. Where that fails, it stays as listed: the fork service's check of ids
// after a copy then still sees it.
func Instances(ctx context.Context, m effect.Machine) ([]Instance, error) {
	out, err := m.Run(ctx, "incus", append(slices.Clone(listWords), "--format", "json")...)
	if err != nil {
		return nil, err
	}
	var all []Instance
	if err := json.NewDecoder(bytes.NewReader(out)).Decode(&all); err != nil {
		return nil, fmt.Errorf("incus list: its output is no JSON array of instances: %w", err)
	}
	for i, listed := range all {
		out, err := reread(ctx, m, listed.Name, listed.Status, len(listed.Config))
		if err == nil && out == nil {
			continue
		}
		var again Instance
		if err == nil && json.Unmarshal(out, &again) == nil {
			all[i] = again
		}
		all[i].Partial = true
	}
	return all, nil
}

// ReadFull reads the one instance of the name, and reports whether Incus holds it. An entry that
// Incus gives in part, as it does while the instance stops, is marked as Partial. It holds its name
// and status alone.
func ReadFull(ctx context.Context, m effect.Machine, name string) (Full, bool, error) {
	// The filter name=NAME matches the whole name, where a bare NAME matches each that starts with it.
	out, err := m.Run(ctx, "incus", "list", "name="+name, "--format", "json")
	if err != nil {
		return Full{}, false, err
	}
	var all []Full
	if err := json.Unmarshal(out, &all); err != nil {
		return Full{}, false, fmt.Errorf("incus list name=%s: its output is no JSON array of instances: %w", name, err)
	}
	for _, one := range all {
		if one.Name == name {
			one.Partial = inPart(one.Status, len(one.Config))
			return one, true, nil
		}
	}
	return Full{}, false, nil
}

// ErrPartial is Init's error of an instance that Incus gives in part, as that entry holds no PID.
var ErrPartial = errors.New("incus cannot read it now, as while it stops")

// Init returns the PID on the host of the instance's init, or 0 where it does not run or Incus lacks it.
func Init(ctx context.Context, m effect.Machine, name string) (int, error) {
	one, _, err := ReadFull(ctx, m, name)
	if err == nil && one.Partial {
		err = fmt.Errorf("the instance %s: %w", name, ErrPartial)
	}
	return one.State.PID, err
}

// inPart reports whether Incus gave an entry in part: by its name and the status Error, with no key
// of its config.
func inPart(status string, keys int) bool { return status == "Error" && keys == 0 }

// reread reads an instance again by its query, which renders no state, where the list gives it in
// part, as inPart tells. It returns the query's JSON, or nil for a whole entry.
func reread(ctx context.Context, m effect.Machine, name, status string, keys int) ([]byte, error) {
	if !inPart(status, keys) {
		return nil, nil
	}
	out, err := m.Run(ctx, "incus", "query", "/1.0/instances/"+name)
	if err != nil {
		return nil, err
	}
	var one struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(out, &one); err != nil || one.Name != name {
		return nil, fmt.Errorf("incus query: its output is not the instance %s", name)
	}
	return out, nil
}

// Strays are the guests of ws that Incus holds and the list lacks: instances that take the
// profile ws and carry another name than the list's. ws deletes none, and reports them. A fork,
// which names its parent, is the fork service's, whatever its profiles.
func Strays(all []Instance, guests []values.Guest) []string {
	var names []string
	for _, i := range all {
		if _, fork := i.Config[handles.ParentKey]; fork {
			continue
		}
		if slices.Contains(i.Profiles, ProfileName) && !slices.ContainsFunc(guests, func(g values.Guest) bool { return g.Name == i.Name }) {
			names = append(names, i.Name)
		}
	}
	return names
}

// SnapshotAge is the age past which a guest's newest snapshot is stale: two days, so that one
// missed @daily snapshot fits within it.
const SnapshotAge = 48 * time.Hour

// Stale names each guest of the list whose newest snapshot is older than SnapshotAge at now. A guest
// with none is stale once its instance is that old, so a new guest passes till its first snapshot.
// A guest that Incus lacks is a fault too, and so is one that it gives in part. A fork takes no
// snapshot, and the list names none.
func Stale(all []Full, guests []string, now time.Time) []fault.Fault {
	var faults []fault.Fault
	add := func(name, text string) {
		faults = append(faults, fault.Fault{Subject: name, Text: name + ": " + text})
	}
	for _, name := range guests {
		at := slices.IndexFunc(all, func(i Full) bool { return i.Name == name })
		if at < 0 {
			add(name, "no instance")
			continue
		}
		i := all[at]
		if i.Partial {
			add(name, "incus cannot read its snapshots now, as while it stops: run again")
			continue
		}
		newest := i.CreatedAt
		for _, s := range i.Snapshots {
			if s.CreatedAt.After(newest) {
				newest = s.CreatedAt
			}
		}
		hours := int(now.Sub(newest) / time.Hour)
		switch {
		case now.Sub(newest) <= SnapshotAge:
		case len(i.Snapshots) == 0:
			add(name, fmt.Sprintf("no snapshot, %d hours after its create", hours))
		default:
			add(name, fmt.Sprintf("its newest snapshot is %d hours old", hours))
		}
	}
	return faults
}

// Running starts a guest that is stopped, as a reboot or a crash leaves it. A guest that Incus
// lacks is the instance's to create, and one that runs is left alone.
type Running struct {
	M    effect.Machine
	Name string
}

// Plan plans the start where the guest is stopped. It fails where Incus gives the guest in part, as
// that entry does not tell whether the guest runs.
func (r Running) Plan(ctx context.Context) ([]resource.Change, error) {
	all, err := Instances(ctx, r.M)
	if err != nil {
		return nil, err
	}
	for _, i := range all {
		switch {
		case i.Name != r.Name:
		case i.Partial:
			return nil, fmt.Errorf("the guest %s: incus cannot read it now: run again", r.Name)
		case i.Status == "Stopped":
			return []resource.Change{start{r}}, nil
		}
	}
	return nil, nil
}

type start struct{ r Running }

func (c start) String() string { return "start the guest " + c.r.Name }

func (c start) Apply(ctx context.Context) error {
	_, err := c.r.M.Run(ctx, "incus", "start", c.r.Name)
	return err
}

// Remove deletes the instance of a guest, with its disk and snapshots. The caller has checked that
// the instance is a guest of ws's, which takes the profile ws.
func Remove(ctx context.Context, m effect.Machine, name string) error {
	_, err := m.Run(ctx, "incus", "delete", "--force", name)
	return err
}

// IsGuest reports whether the instances hold a guest of ws's called name: one with the profile ws.
func IsGuest(all []Instance, name string) bool {
	return slices.ContainsFunc(all, func(i Instance) bool { return i.Name == name && slices.Contains(i.Profiles, ProfileName) })
}
