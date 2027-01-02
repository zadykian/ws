package incus

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// guestKind is incus's instance. launch makes one from the image and starts it, and config edit
// replaces the writable keys, which are the instance's own, less what Incus fills.
func guestKind(alias string) object.Kind {
	return object.Kind{
		Noun:   "guest",
		List:   listWords,
		Create: []string{"launch", "local:" + alias, object.NameArg},
		Edit:   []string{"config", "edit", object.NameArg},
		Keys:   []string{"description", "architecture", "config", "devices", "ephemeral", "profiles", "stateful"},
	}
}

// Guest is the instance of the guest g, with its id on the host. Each of extra, the host's
// registry mirrors, adds a device, and a mirror device that extra lacks is removed. Each device is
// whole, as a device of an instance replaces the profile's. The seed is a key of the create alone.
// An instance with no profile ws is no guest of ws's.
func Guest(m effect.Machine, g values.Guest, id int, gpu bool, alias string, extra ...handles.Handle) object.Object {
	devices := map[string]any{"eth0": nicDevice(nicKeys(g)), "root": rootDevice(string(g.Disk)), "gpu": gpuDevice(gpu)}
	for _, v := range GuestVolumes() {
		devices[v.Device] = v.mount(g.Name)
	}
	for _, h := range append(handles.All(), extra...) {
		devices[h.Device] = h.Proxy(GuestDir{Name: g.Name}.Path(), id)
	}
	// A mirror that the list lacks takes its device off a guest that holds one, as a nil does.
	for _, h := range handles.Mirrors(handles.MaxMirrors) {
		if _, ok := devices[h.Device]; !ok {
			devices[h.Device] = nil
		}
	}
	return object.Object{
		M: m, Kind: guestKind(alias), Name: g.Name,
		Want: map[string]any{
			"description": "ws's guest " + g.Name,
			"profiles":    []any{ProfileName},
			"config":      map[string]any{"limits.cpu": limit(g.CPU > 0, strconv.Itoa(g.CPU)), "limits.memory": limit(g.Memory != "", g.Memory), handles.IDKey: strconv.Itoa(id)},
			"devices":     devices,
		},
		First: map[string]any{"config": map[string]any{vendorKey: vendorData(g.RootKeys())}},
		Check: func(have map[string]any) error {
			if profiles, _ := have["profiles"].([]any); !slices.Contains(profiles, any(ProfileName)) {
				return fmt.Errorf("lacks the profile %s of ws's guests: remove or rename the instance", ProfileName)
			}
			return nil
		},
		Reread: func(ctx context.Context, listed map[string]any) ([]byte, error) {
			status, _ := listed["status"].(string)
			config, _ := listed["config"].(map[string]any)
			out, err := reread(ctx, m, g.Name, status, len(config))
			if err != nil {
				return nil, fmt.Errorf("incus cannot read it now: run again: %w", err)
			}
			return out, nil
		},
	}
}

// limit is a cap's value where the guest sets one, and else a nil, which removes the key: the guest
// takes the whole machine's.
func limit(set bool, value string) any {
	if !set {
		return nil
	}
	return value
}

// vendorKey is the instance's key that holds its vendor-data, which the image's template reads.
const vendorKey = "cloud-init.vendor-data"

// vendorData gives a new guest's root its host's keys at the first boot, as the installer's answers
// give a host's. So root's login waits on no setup and no download. cloud-init writes the file once,
// so a key that joins later comes by the guest's setup.
func vendorData(rootKeys string) string {
	return fmt.Sprintf("#cloud-config\nwrite_files:\n"+
		"  - path: /root/.ssh/authorized_keys\n    owner: root:root\n    permissions: \"0600\"\n    content: %q\n",
		rootKeys)
}

// nvidiaVendor is NVIDIA's PCI vendor ID, as Incus's gpu device names it.
const nvidiaVendor = "10de"

// gpuDevice gives a guest NVIDIA's card, which several guests may hold at once, time-sliced and
// with no memory isolation between them. Incus passes /dev/nvidia* as they exist when the guest
// starts, and the role nvidia waits for them. Off, the device is nil, which removes it.
func gpuDevice(on bool) any {
	if !on {
		return nil
	}
	return map[string]any{"type": "gpu", "vendorid": nvidiaVendor}
}

// nicKeys are the NIC's own keys. Its address is the one that the bridge's DHCP leases the guest.
func nicKeys(g values.Guest) map[string]any {
	return map[string]any{"host_name": g.Port(), "ipv4.address": g.Address}
}

// Guests returns the resources that settle the guests of the list: the directories, the image where
// Incus lacks a listed guest, then the guests' chains at once. A guest's chain holds its volumes,
// its instance, its start and its setup by the host's ws, of version. A chain writes its own guest
// alone, and each line it prints starts with the guest's name. The guests are the host's load's. It
// fails where a guest's own values do not read, before it reads Incus. It fails too where
// refuseAddresses does, before any instance is made or edited. A guest of ws's that the list lacks
// gets a warning on out, and no deletion, and a new guest's picked address a note. Each guest takes
// the extra handles as devices.
func Guests(ctx context.Context, m effect.Machine, guests []values.Guest, version string, out effect.Out, extra ...handles.Handle) ([]resource.Resource, error) {
	gpus := make([]bool, len(guests))
	for i, g := range guests {
		own, err := g.Own()
		if err != nil {
			return nil, err
		}
		gpus[i] = own.Nvidia.GPU
	}
	image := Image{M: m}
	alias, err := image.Alias(ctx)
	if err != nil {
		return nil, err
	}
	held, err := Instances(ctx, m)
	if err != nil {
		return nil, err
	}
	if err := refuseAddresses(held, guests); err != nil {
		return nil, err
	}
	ids, err := guestIDs(held, guests)
	if err != nil {
		return nil, err
	}
	strays := Strays(held, guests)
	for _, name := range strays {
		out.Warn("the guest %s is not in WS_INCUS_GUESTS, so it stays: remove it by ws ubuntu host guests remove %s", name, name)
	}
	// A note, not a warning: the host job fails a run on a warning, and a new guest is no fault.
	for _, g := range guests {
		if g.Picked() && !IsGuest(held, g.Name) {
			out.Say("the guest %s takes %s at its create, the lowest address free from .10 now", g.Name, g.Address)
		}
	}
	dirs := strayDirs(held, strays)
	for i, g := range guests {
		dirs = append(dirs, GuestDir{Name: g.Name, ID: ids[i]})
	}
	outs := resource.NewOuts(out)
	chains := make(resource.AtOnce, len(guests))
	for i, g := range guests {
		named := outs.Named(g.Name)
		var parts []resource.Resource
		for _, v := range GuestVolumes() {
			parts = append(parts, v.Object(m, g))
		}
		parts = append(parts, Guest(m, g, ids[i], gpus[i], alias, extra...), Running{M: m, Name: g.Name})
		chains[i] = resource.Chain{Name: g.Name, Out: named, Parts: append(parts, SetUp(m, g, version, false, named)...)}
	}
	steps := []resource.Resource{dirsFile(m, dirs), Dirs{M: m, Guests: dirs}}
	if slices.ContainsFunc(guests, func(g values.Guest) bool { return lacks(held, g.Name) }) {
		steps = append(steps, image)
	}
	return append(steps, chains), nil
}

// lacks reports whether Incus holds no instance of the name. An instance of another profile counts
// as held, as the guest's chain refuses it and launches nothing.
func lacks(held []Instance, name string) bool {
	return !slices.ContainsFunc(held, func(i Instance) bool { return i.Name == name })
}

// refuseAddresses fails where Incus cannot give each guest its address of the list: a held guest's
// NIC has another, or another instance's NIC has it.
func refuseAddresses(held []Instance, guests []values.Guest) error {
	if err := refuseMovedGuests(held, guests); err != nil {
		return err
	}
	return refuseTakenAddresses(held, guests)
}

// refuseTakenAddresses fails where another instance's NIC holds a guest's address, as a stopped fork
// does until its removal. Incus would refuse the guest's launch with an error that names no instance.
func refuseTakenAddresses(held []Instance, guests []values.Guest) error {
	for _, g := range guests {
		for _, inst := range held {
			if inst.Name == g.Name || !inst.holds(g.Address) {
				continue
			}
			holder := inst.Name
			if parent, fork := inst.Config[handles.ParentKey]; fork {
				holder += ", a fork of " + parent + ","
			}
			return fmt.Errorf("guest %s takes %s, which %s holds: write another address, or remove %s",
				g.Name, g.Address, holder, inst.Name)
		}
	}
	return nil
}

// refuseMovedGuests fails where a guest of ws's that Incus holds has another address on its NIC than
// the list gives. Incus would lease the new one at once, while the guest keeps its old lease for up
// to an hour and reaches nothing.
func refuseMovedGuests(held []Instance, guests []values.Guest) error {
	for _, g := range guests {
		for _, inst := range held {
			if inst.Name != g.Name || !slices.Contains(inst.Profiles, ProfileName) {
				continue
			}
			if have := inst.ExpandedDevices["eth0"]["ipv4.address"]; have != "" && have != g.Address {
				return fmt.Errorf("guest %s holds %s, not the list's %s: write %s again, "+
					"or take the guest out of WS_INCUS_GUESTS, run ws ubuntu host guests remove %s and list it again",
					g.Name, have, g.Address, have, g.Name)
			}
		}
	}
	return nil
}

// guestValuesPath is where a guest reads its values, as a host does.
const guestValuesPath = "/etc/ws/values.yml"

// signPub is where a guest's git finds the .pub of its signing key, whose key the host's agent
// holds. sshAgentKeysUnit makes the .pub on the host, before any guest's launch.
const (
	signPub          = "/root/.ssh/ws-sign.pub"
	sshAgentKeysUnit = "state/sshagent-keys"
	registryUnit     = "state/registry-instances"
)

// SetUp returns the resources that set a running guest up. It pushes ws's binary and the host's
// mise, the guest's own values and the .pub of its signing key, then runs the guest's setup. The
// host's setup put mise at ws's pin, so the guest's setup downloads none. The guest's copy of its
// values is its own file, where the host holds one, then the host's keys (Guest.PushedKeys). Every
// guest gets the file that names the registry mirrors, and the host's file of git's servers where
// the host holds one. A release's ws holds its tree, which the guest's setup unpacks. Where
// version, the host's ws's, names no release, the host's tree goes too, and the guest runs it in
// place. The setup is due where the guest's own plan is, or always with force. What the setup
// prints goes to out.
func SetUp(m effect.Machine, g values.Guest, version string, force bool, out effect.Out) []resource.Resource {
	steps := []resource.Resource{
		Pushed{M: m, Guest: g.Name, From: wsInGuest, To: wsInGuest, Mode: "0755"},
		Pushed{M: m, Guest: g.Name, From: setup.MisePath, To: setup.MisePath, Mode: "0755"},
		Pushed{M: m, Guest: g.Name, From: g.File(), To: guestValuesPath, Mode: "0600", Empty: true, After: g.PushedKeys()},
		Pushed{M: m, Guest: g.Name, From: path.Join(values.SSHAgentKeyDir, "guests", g.Name, "sign.pub"), To: signPub, Mode: "0644",
			MadeBy: sshAgentKeysUnit},
		Pushed{M: m, Guest: g.Name, From: values.MirrorsFile, To: values.MirrorsFile, Mode: "0644", MadeBy: registryUnit},
		Pushed{M: m, Guest: g.Name, From: values.GitServersFile, To: values.GitServersFile, Mode: "0644", Optional: true},
	}
	inPlace := !check.Release(version)
	if inPlace {
		steps = append(steps, Tree{M: m, Guest: g.Name, Dir: setup.TreeDir})
	}
	return append(steps, Setup{M: m, Name: g.Name, Force: force, InPlace: inPlace, Out: out})
}
