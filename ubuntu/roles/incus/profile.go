package incus

import (
	"maps"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
)

// ProfileName is the profile that each guest takes.
const ProfileName = "ws"

const profileDescription = "ws: an unprivileged guest on the bridge, with its disk in the pool"

// KernelModules are what a guest's Docker needs and a guest cannot load: Incus loads them on the
// host as the guest starts. br_netfilter stays out, as Incus filters a guest's frames in nft's
// bridge family.
var KernelModules = []string{
	"overlay", "veth", "bridge", "ip_tables", "nf_nat", "nft_compat", "nft_chain_nat", "xt_conntrack", "xt_MASQUERADE",
	"xt_addrtype",
}

var profileKind = object.Kind{
	Noun:   "profile",
	List:   []string{"profile", "list"},
	Create: []string{"profile", "create", object.NameArg},
	Edit:   []string{"profile", "edit", object.NameArg},
	Keys:   []string{"description", "config", "devices"},
}

// Profile is what each guest takes: unprivileged, with its own range of IDs, nesting for the
// Docker it runs, and no /dev/incus, whose answers hold the instance's config. Its NIC's MAC filter
// and port isolation let a guest send from its own MAC alone and reach no other guest at layer 2.
// It holds no proxy: each guest's runs as that guest's id (otlpDevice).
func Profile(m effect.Machine) object.Object {
	config := profileConfig()
	config["boot.autostart"] = "true"
	config["snapshots.schedule"], config["snapshots.expiry"] = snapshotSchedule, snapshotExpiry
	return profile(m, ProfileName, profileDescription, config)
}

// ForkProfile is what each fork takes: a guest's profile less its autostart and its snapshots. A
// local key cannot drop a profile's schedule, so a fork needs a profile of its own. Incus starts
// a fork after a reboot where it ran before.
func ForkProfile(m effect.Machine) object.Object {
	return profile(m, handles.ForkProfile, "ws: a fork of a guest, with no autostart and no snapshot", profileConfig())
}

// profileConfig is the keys that a guest's profile and a fork's share.
func profileConfig() map[string]any {
	return map[string]any{
		"security.privileged":     "false",
		"security.nesting":        "true",
		"security.idmap.isolated": "true",
		"security.guestapi":       "false",
		"linux.kernel_modules":    strings.Join(KernelModules, ","),
	}
}

// profile is the profile name with its config, its NIC and its disk.
func profile(m effect.Machine, name, description string, config map[string]any) object.Object {
	return object.Object{
		M: m, Kind: profileKind, Name: name,
		Want: map[string]any{
			"description": description,
			"config":      config,
			"devices":     map[string]any{"eth0": nicDevice(nil), "root": rootDevice("")},
		},
	}
}

// A guest's disk is snapshotted every day, and a snapshot expires after two weeks. A schedule with
// no expiry keeps every snapshot, which fill the pool's space outside the quotas (see Pool). The
// doctor's check disks-snapshots fails a guest whose newest is older than SnapshotAge.
const (
	snapshotSchedule = "@daily"
	snapshotExpiry   = "2w"
)

// nicDevice is the profile's NIC, with the keys of extra laid over it. A guest's own NIC takes
// the profile's keys and adds its port's name and its address. A device of an instance replaces
// the profile's of the same name as a whole. The NIC holds the ACLs, and drops egress and ingress
// but for what they allow: a guest reaches the internet, and the tailnet and the host reach it.
// Incus passes the NIC's own address alone, and no IPv6.
func nicDevice(extra map[string]any) map[string]any {
	nic := map[string]any{
		"type": "nic", "network": BridgeName, "name": "eth0",
		"security.mac_filtering": "true", "security.port_isolation": "true",
		"security.ipv4_filtering": "true", "security.ipv6_filtering": "true",
		"security.acls":                        ACLName + "," + IngressACLName,
		"security.acls.default.egress.action":  "drop",
		"security.acls.default.ingress.action": "drop",
	}
	maps.Copy(nic, extra)
	return nic
}

// rootDevice is the profile's disk on the pool, with a quota where size is set: a guest's own.
func rootDevice(size string) map[string]any {
	root := map[string]any{"type": "disk", "path": "/", "pool": PoolName}
	if size != "" {
		root["size"] = size
	}
	return root
}
