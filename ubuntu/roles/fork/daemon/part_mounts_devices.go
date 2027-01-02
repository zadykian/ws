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
	if maps.Equal(anc.Devices[deviceName(id)], deviceKeys(name)) {
		return nil
	}
	return m.replace(ctx, anc, name, id)
}

// replace adds the fork's device to anc, which drops one that it holds under that name first.
func (m *mounts) replace(ctx context.Context, anc Instance, name string, id int) error {
	if _, held := anc.Devices[deviceName(id)]; held {
		if err := m.detach(ctx, anc.Name, deviceName(id)); err != nil {
			return err
		}
	}
	return m.add(ctx, anc, name, id)
}

// add adds the fork's device to anc by a patch, as incus config device add can fail beside a create
// that numbers a fork of anc. A running one binds the device's source as it takes it.
func (m *mounts) add(ctx context.Context, anc Instance, name string, id int) error {
	return patch(ctx, m.s.M, anc.Name, edit{Devices: map[string]map[string]string{deviceName(id): deviceKeys(name)}})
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
