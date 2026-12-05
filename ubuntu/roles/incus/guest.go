package incus

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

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
		List:   []string{"list"},
		Create: []string{"launch", "local:" + alias, object.NameArg},
		Edit:   []string{"config", "edit", object.NameArg},
		Keys:   []string{"description", "architecture", "config", "devices", "ephemeral", "profiles", "stateful"},
	}
}

// Guest is the instance of the guest that tunnel t names. It holds the profile ws, its limits, its
// id on the host, its NIC with its slot's address as a route and its disk. It mounts its Docker volume and its
// claude volume. Its links reach SigNoz, the agent of its key, its git proxy to GitHub, the host's apt cache and the
// fork service. Each of extra, the host's build cache and registry mirrors, adds one, and a mirror
// device that extra lacks is removed. Where gpu is on, it holds the host's NVIDIA card too. Each
// device is whole, as a device of an instance replaces the profile's. The seed, its network-config
// and its vendor-data, is a key of the create alone. An instance with no profile ws is no guest of
// ws's.
func Guest(m effect.Machine, t values.GuestTunnel, id int, gpu bool, alias string, extra ...handles.Handle) object.Object {
	g := t.Guest
	devices := map[string]any{"eth0": nicDevice(nicKeys(t)), "root": rootDevice(g.Disk), "gpu": gpuDevice(gpu),
		DockerDevice: dockerDevice(DockerVolumeName(g.Name)), handles.ClaudeDevice: claudeDevice(handles.ClaudeVolume(g.Name))}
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
			"config":      map[string]any{"limits.cpu": strconv.Itoa(g.CPU), "limits.memory": g.Memory, idKey: strconv.Itoa(id)},
			"devices":     devices,
		},
		First: map[string]any{"config": map[string]any{seedKey: seedNetwork(t), vendorKey: vendorData}},
		Check: func(have map[string]any) error {
			if profiles, _ := have["profiles"].([]any); !slices.Contains(profiles, any(ProfileName)) {
				return fmt.Errorf("it takes no profile %s: it is no guest of ws's, and ws never turns an instance into one", ProfileName)
			}
			return nil
		},
	}
}

// seedKey is the instance's key that holds its network-config, which the image's template reads.
const seedKey = "cloud-init.network-config"

// vendorKey is the instance's key that holds its vendor-data, which the image's template reads.
const vendorKey = "cloud-init.vendor-data"

// vendorData gives a new guest's root the GitHub account's keys at its first boot, as the
// installer gives a host's. The guest's lockout guard then passes, and ws copies no key of the
// host's. A failed import leaves no key, and the check fails cloud-init, whose log says why.
const vendorData = "#cloud-config\nruncmd:\n  - [ssh-import-id, gh:zadykian]\n  - [test, -s, /root/.ssh/authorized_keys]\n"

// nvidiaVendor is NVIDIA's PCI vendor ID, as Incus's gpu device names it.
const nvidiaVendor = "10de"

// gpuDevice gives a guest NVIDIA's card, which several guests may hold at once, time-sliced and
// with no memory isolation between them. Incus passes /dev/nvidia* as they exist when the guest
// starts, and the role nvidia waits for them. With the switch off the device is nil, which removes it.
func gpuDevice(on bool) any {
	if !on {
		return nil
	}
	return map[string]any{"type": "gpu", "vendorid": nvidiaVendor}
}

// nicKeys are the NIC's own keys: its port's name and its address, and the slot's address as a
// route. Incus then sends that address to this NIC, which is where the host's tunnel for the guest
// delivers. The guest of WS_PRIVATE_NETWORK takes the egress ACL that leaves the VPN's floors out
// of its drop.
func nicKeys(t values.GuestTunnel) map[string]any {
	keys := map[string]any{"host_name": t.Guest.Port(), "ipv4.address": t.Guest.Address, "ipv4.routes": t.SlotAddress().String() + "/32"}
	if t.Guest.Private() {
		keys["security.acls"] = VPNACLName + "," + IngressACLName
	}
	return keys
}

// seedNetwork is the guest's network-config. It holds DHCP on eth0, which gives the NIC's address,
// and the slot's address. The tunnel ends on the host, which routes that address to the guest. So
// the guest holds it as a host route.
func seedNetwork(t values.GuestTunnel) string {
	return fmt.Sprintf("version: 2\nethernets:\n  eth0:\n    dhcp4: true\n    addresses: [%s/32]\n", t.SlotAddress())
}

// Guests returns the resources that settle each guest of the list, in order: its instance, its
// start, and its setup by the host's ws, of version. The guests are the host's load's, each with
// its tunnel. It fails where a guest has none, before it reads Incus: every guest needs a slot. It
// fails too where a held guest's seed names another slot, before any instance is made or edited.
// A guest of ws's that the list lacks gets a warning on out, and no deletion. Each guest takes the
// extra handles as devices.
func Guests(ctx context.Context, m effect.Machine, guests []values.Guest, version string, out effect.Out, extra ...handles.Handle) ([]resource.Resource, error) {
	tunnels := make([]values.GuestTunnel, len(guests))
	for i, g := range guests {
		var err error
		if tunnels[i], err = g.Resolved(); err != nil {
			return nil, err
		}
	}
	alias, err := Image{M: m}.Alias(ctx)
	if err != nil {
		return nil, err
	}
	held, err := Instances(ctx, m)
	if err != nil {
		return nil, err
	}
	if err := refuseChangedSlots(held, guests, tunnels); err != nil {
		return nil, err
	}
	ids, err := guestIDs(held, guests)
	if err != nil {
		return nil, err
	}
	strays := Strays(held, guests)
	for _, name := range strays {
		out.Warn("the guest %s is not in WS_INCUS_GUESTS: ws deletes none, so remove it by hand with ws ubuntu host guests remove %s", name, name)
	}
	dirs := strayDirs(held, strays)
	for i, g := range guests {
		dirs = append(dirs, GuestDir{Name: g.Name, ID: ids[i]})
	}
	steps := []resource.Resource{dirsFile(m, dirs), Dirs{M: m, Guests: dirs}}
	for i, g := range guests {
		steps = append(steps, DockerVolume(m, g), ClaudeVolume(m, g), Guest(m, tunnels[i], ids[i], g.Own().Nvidia.GPU, alias, extra...),
			Running{M: m, Name: g.Name})
		steps = append(steps, SetUp(m, g, version, false, out)...)
	}
	return append(steps, BridgeACLsOff(m)), nil
}

// refuseChangedSlots fails where a guest of ws's that Incus holds has a seed that names another
// slot's address than its values do. The seed is the create's alone, so an edit of the route would
// send the tunnel's traffic to an address that the guest does not hold.
func refuseChangedSlots(held []Instance, guests []values.Guest, tunnels []values.GuestTunnel) error {
	for i, g := range guests {
		for _, inst := range held {
			if inst.Name != g.Name || !slices.Contains(inst.Profiles, ProfileName) {
				continue
			}
			have, ok := seedAddress(inst.Config[seedKey])
			if want := tunnels[i].SlotAddress().String(); ok && have != want {
				return fmt.Errorf("the guest %s holds %s from its seed and its values name %s: "+
					"name its old slot again in %s, or take it out of WS_INCUS_GUESTS, run ws ubuntu host guests remove %s "+
					"with the old slot still in %s, then set the new slot and list it again",
					g.Name, have, want, g.File(), g.Name, g.File())
			}
		}
	}
	return nil
}

// seedAddress reads the slot's address off a guest's network-config, and reports whether it holds one.
func seedAddress(seed string) (string, bool) {
	var cfg struct {
		Ethernets map[string]struct {
			Addresses []string `yaml:"addresses"`
		} `yaml:"ethernets"`
	}
	if yaml.Unmarshal([]byte(seed), &cfg) != nil {
		return "", false
	}
	for _, addr := range cfg.Ethernets["eth0"].Addresses {
		if ip, _, ok := strings.Cut(addr, "/"); ok {
			return ip, true
		}
	}
	return "", false
}

// guestValuesPath is where a guest reads its values, as a host does.
const guestValuesPath = "/etc/ws/values.yml"

// signPub is where a guest's git finds the .pub of its signing key, whose key the host's agent
// holds. sshAgentKeysUnit makes the .pub on the host, before any guest's launch.
const (
	signPub          = "/root/.ssh/ws-sign.pub"
	sshAgentKeysUnit = "state/ssh-agent-keys"
	registryUnit     = "state/registry-instances"
)

// SetUp returns the resources that set a running guest up. It pushes ws's binary, the guest's own
// values and the .pub of its signing key, then runs the guest's setup. The values file is the
// guest's own on the host, and is pushed where the host holds one, the VPN's resolver after it
// for the guest of WS_PRIVATE_NETWORK. That guest gets the host's file of git's servers too, where
// the host holds one. Every guest gets the file that names the registry mirrors. The .pub is the host's, which never lacks it. Where version, the host's ws's, names no release, the guest has no tag to check
// out. So the host's tree goes too, and the guest runs it in place. The setup is due where the
// guest's own plan is, or always with force. What the setup prints goes to out.
func SetUp(m effect.Machine, g values.Guest, version string, force bool, out effect.Out) []resource.Resource {
	steps := []resource.Resource{
		Pushed{M: m, Guest: g.Name, From: wsInGuest, To: wsInGuest, Mode: "0755"},
		Pushed{M: m, Guest: g.Name, From: g.File(), To: guestValuesPath, Mode: "0600", Optional: true, After: g.PushedKeys()},
		Pushed{M: m, Guest: g.Name, From: path.Join(values.SSHAgentKeyDir, "guests", g.Name, "sign.pub"), To: signPub, Mode: "0644",
			MadeBy: sshAgentKeysUnit},
	}
	steps = append(steps, Pushed{M: m, Guest: g.Name, From: values.MirrorsFile, To: values.MirrorsFile, Mode: "0644", MadeBy: registryUnit})
	if g.Private() {
		steps = append(steps, Pushed{M: m, Guest: g.Name, From: values.GitServersFile, To: values.GitServersFile, Mode: "0644",
			Optional: true})
	}
	inPlace := !check.Release(version)
	if inPlace {
		steps = append(steps, Tree{M: m, Guest: g.Name, Dir: setup.TreeDir})
	}
	return append(steps, Setup{M: m, Name: g.Name, Force: force, InPlace: inPlace, Out: out})
}
