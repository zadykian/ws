package daemon

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/ubuntu/handles"
)

// devicePrefix starts the name of each device of a fork's root in an ancestor. The handle device
// fork never takes it, and a device of another kind takes another prefix.
const devicePrefix = "fork-"

// deviceName is the device of the fork whose id is id, fork-N with N its id less IDBase.
func deviceName(id int) string { return devicePrefix + strconv.Itoa(id-handles.IDBase) }

// devicePath is where an ancestor sees the fork's root.
func devicePath(name string) string { return "/forks/" + name }

// deviceKeys are the keys of the fork's device in an ancestor: the root of its mount, read-only,
// its ids shifted to the ancestor's. The fork's Docker volume is another dataset, which it leaves out.
func deviceKeys(name string) map[string]string {
	return map[string]string{"type": "disk", "source": filepath.Join(mountDir(name), rootfs),
		"path": devicePath(name), "readonly": "true", "shift": "true"}
}

// forkDevices returns an instance's own devices of forks' roots, by name.
func forkDevices(devices map[string]map[string]string) []string {
	var out []string
	for _, dev := range slices.Sorted(maps.Keys(devices)) {
		if strings.HasPrefix(dev, devicePrefix) {
			out = append(out, dev)
		}
	}
	return out
}

// instancesByName indexes the instances by their names.
func instancesByName(all []Instance) map[string]Instance {
	out := make(map[string]Instance, len(all))
	for _, i := range all {
		out[i.Name] = i
	}
	return out
}

// attach gives anc the fork's device, where it holds none or another under that name, as a fork
// gone before the service's restart left. A running ancestor takes it as it runs.
func (m *mounts) attach(ctx context.Context, anc Instance, name string, id int) error {
	if have, held := anc.Devices[deviceName(id)]; held {
		if maps.Equal(have, deviceKeys(name)) {
			return nil
		}
		if err := m.detach(ctx, anc.Name, deviceName(id)); err != nil {
			return err
		}
	}
	return m.add(ctx, anc, name, id)
}

// add adds the fork's device to anc, and records the start of a running one that so bound it.
func (m *mounts) add(ctx context.Context, anc Instance, name string, id int) error {
	args := []string{"config", "device", "add", anc.Name, deviceName(id), "disk"}
	keys := deviceKeys(name)
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if k != "type" {
			args = append(args, k+"="+keys[k])
		}
	}
	m.s.reader.Invalidate()
	if _, err := incus(ctx, m.s.M, editLimit, args...); err != nil {
		return err
	}
	if anc.Status == "Running" {
		m.bound[bindKey(anc.Name, name)] = anc.LastUsed
	}
	return nil
}

// detach removes the device dev from the instance.
func (m *mounts) detach(ctx context.Context, instance, dev string) error {
	m.s.reader.Invalidate()
	_, err := incus(ctx, m.s.M, editLimit, "config", "device", "remove", instance, dev)
	return err
}
