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

// deviceName is the device of the fork whose id is id.
func deviceName(id int) string { return devicePrefix + strconv.Itoa(id-handles.IDBase) }

// devicePath is where an ancestor sees the fork's root.
func devicePath(name string) string { return "/forks/" + name }

// deviceKeys are the keys of the fork's device in an ancestor: the root of its mount, read-only,
// its ids shifted to the ancestor's. The fork's Docker volume is another dataset, which it leaves
// out.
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

// add adds the fork's device to anc. A running one binds the device's source as it takes it.
func (m *mounts) add(ctx context.Context, anc Instance, name string, id int) error {
	args := []string{"config", "device", "add", anc.Name, deviceName(id), "disk"}
	keys := deviceKeys(name)
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if k != "type" {
			args = append(args, k+"="+keys[k])
		}
	}
	_, err := incus(ctx, m.s.M, editLimit, args...)
	return err
}

// etagChanged is in the error of an edit that Incus refuses, as another write came between the
// edit's read of the instance and its update.
const etagChanged = "ETag doesn't match"

// detach takes the devices from the instance in one command, which removes none where the instance
// lacks one. It tries a changed ETag 3 times, then takes one device at a time.
func (m *mounts) detach(ctx context.Context, instance string, devs ...string) error {
	if len(devs) == 0 {
		return nil
	}
	var err error
	for range 3 {
		if err = m.remove(ctx, instance, devs...); err == nil || !strings.Contains(err.Error(), etagChanged) {
			return err
		}
	}
	if len(devs) == 1 {
		return err
	}
	for _, dev := range devs {
		if err := m.detach(ctx, instance, dev); err != nil {
			return err
		}
	}
	return nil
}

func (m *mounts) remove(ctx context.Context, instance string, devs ...string) error {
	_, err := incus(ctx, m.s.M, editLimit, append([]string{"config", "device", "remove", instance}, devs...)...)
	return err
}
