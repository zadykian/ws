package incus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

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
	// CreatedAt is the time of its create, and Snapshots its disk's snapshots, oldest first.
	CreatedAt time.Time  `json:"created_at"`
	Snapshots []Snapshot `json:"snapshots"`
	// State holds the PID on the host of a running instance's init.
	State struct {
		PID int `json:"pid"`
	} `json:"state"`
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

// Snapshot is a snapshot of an instance, by its own name.
type Snapshot struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Instances lists every instance that Incus holds. incusd lists one whose state it cannot render,
// as while it stops, by its name and the status Error alone, so a reader would miss its id and
// label. Each such entry is read again by its query, which renders no state.
func Instances(ctx context.Context, m effect.Machine) ([]Instance, error) {
	out, err := m.Run(ctx, "incus", "list", "--format", "json")
	if err != nil {
		return nil, err
	}
	var all []Instance
	if err := json.NewDecoder(bytes.NewReader(out)).Decode(&all); err != nil {
		return nil, fmt.Errorf("incus list: its output is no JSON array of instances: %w", err)
	}
	for i, inst := range all {
		if inst.Status == "Error" && len(inst.Config) == 0 {
			all[i] = queried(ctx, m, inst)
		}
	}
	return all, nil
}

// queried is the instance as incus query reads it, or the entry as listed where the query fails.
// The fork service's check after a copy then still catches an id that two instances hold.
func queried(ctx context.Context, m effect.Machine, listed Instance) Instance {
	out, err := m.Run(ctx, "incus", "query", "/1.0/instances/"+listed.Name)
	var one Instance
	if err != nil || json.Unmarshal(out, &one) != nil || one.Name != listed.Name {
		return listed
	}
	return one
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
// A guest that Incus lacks is a fault too. A fork takes no snapshot, and the list names none.
func Stale(all []Instance, guests []string, now time.Time) []string {
	var faults []string
	for _, name := range guests {
		at := slices.IndexFunc(all, func(i Instance) bool { return i.Name == name })
		if at < 0 {
			faults = append(faults, name+": no instance")
			continue
		}
		i := all[at]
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
			faults = append(faults, fmt.Sprintf("%s: no snapshot, %d hours after its create", name, hours))
		default:
			faults = append(faults, fmt.Sprintf("%s: its newest snapshot is %d hours old", name, hours))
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

// Plan plans the start where the guest is stopped.
func (r Running) Plan(ctx context.Context) ([]resource.Change, error) {
	all, err := Instances(ctx, r.M)
	if err != nil {
		return nil, err
	}
	for _, i := range all {
		if i.Name == r.Name && i.Status == "Stopped" {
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
