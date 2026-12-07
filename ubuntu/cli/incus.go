package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/roles/registry"
	"github.com/zadykian/ws/ubuntu/values"
)

// newIncusCmd returns ws ubuntu host incus: the commands that the incus role's units run, one for
// each object that ws makes in Incus.
func newIncusCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("incus", "the incus role's objects, which its units make",
		incusACL(p),
		incusIngress(p),
		incusObject(p, "pool", "make Incus's ZFS pool on the device of WS_INCUS_POOL_SOURCE",
			"It reads the pool from incus, and creates it where it is missing, from the keys that ws declares, on a "+
				"partition or a whole disk. It fails where the pool was made on another device, as Incus never moves a pool.",
			func(v values.Incus) resource.Resource { return incus.Pool(p.Machine, v) }),
		incusObject(p, "bridge", "make the guests' bridge",
			"It creates incusbr0 where it is missing, and edits the keys that ws declares where they differ: its "+
				"subnet, its DHCP's resolvers, NAT and no IPv6. It leaves an ACL that an earlier ws put there to guests, which removes it.",
			func(v values.Incus) resource.Resource { return incus.Bridge(p.Machine, v) }),
		procedure("profile", "make the profiles that each guest and each fork take",
			"It creates the profiles ws and ws-fork where they are missing, and edits the keys and devices that ws declares "+
				"where they differ: unprivileged, nesting, an isolated NIC on the bridge with the ACLs, and the disk on the pool. "+
				"A fork's holds no autostart and no snapshot.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return []resource.Resource{incus.Profile(p.Machine), incus.ForkProfile(p.Machine)}, nil
			}),
		incusObject(p, "image", "import the image that the guests launch from",
			"It downloads Ubuntu's root tarball of the pinned release, checked against its SHA-256, writes the "+
				"metadata with the cloud-init seed's templates, and imports both under an alias that names the release "+
				"and the metadata. Where Incus holds the alias, it does nothing.",
			func(values.Incus) resource.Resource { return incus.Image{M: p.Machine} }),
		incusObject(p, "owned", "fill the host's sets with each guest's address",
			"It reads the sets owned4 of ws_sources and vpn4 of ws_guest_out, then the instances. It adds the address "+
				"and port of each guest of WS_INCUS_GUESTS that owned4 lacks, and the address of the guest of "+
				"WS_PRIVATE_NETWORK that vpn4 lacks. It destroys an element that none holds. It leaves each element whose "+
				"address a fork's NIC holds, which the fork service adds and destroys.",
			func(v values.Incus) resource.Resource { return incus.Owned{M: p.Machine, Guests: v.Guests} }),
		incusGuests(p))
}

// incusACL returns ws ubuntu host incus acl: the two egress ACLs. Each guest takes the first, and
// the guest of WS_PRIVATE_NETWORK the second, which leaves the host's floors out of its drop.
func incusACL(p enginecli.Env) *cobra.Command {
	return procedure("acl", "make the egress ACLs of the guests",
		"It reads each ACL from incus, and creates it where it is missing, or edits its description and its egress "+
			"rules where they differ. ws-egress drops the private ranges, Azure's platform address and the host's global "+
			"addresses outside the ranges, which ip lists, and allows the rest. ws-egress-vpn, which the guest of "+
			"WS_PRIVATE_NETWORK takes, drops the same less the ranges of WS_IKEWARD_FLOORS.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			h, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return []resource.Resource{incus.EgressACL(p.Machine), incus.VPNEgressACL(p.Machine, h.Ikeward.FloorPrefixes())}, nil
		})
}

// incusIngress returns ws ubuntu host incus ingress: the ACL of what reaches the guests.
func incusIngress(p enginecli.Env) *cobra.Command {
	return procedure("ingress", "make the ingress ACL of the guests",
		"It reads the ACL from incus, and creates it where it is missing, or edits its ingress rules where they "+
			"differ. It allows the tailnet's range to reach each guest's address and its address in WS_SLOT's "+
			"subnet, and the host to reach its TCP 22. Each NIC drops the rest.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			h, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return []resource.Resource{incus.IngressACL(p.Machine, h.Incus)}, nil
		})
}

// incusGuests returns ws ubuntu host incus guests. It launches or edits each guest of the host's
// list, starts a stopped one, and sets each up.
func incusGuests(p enginecli.Env) *cobra.Command {
	return procedure("guests", "launch, edit, start and set up each guest of WS_INCUS_GUESTS",
		"It first writes /etc/tmpfiles.d/ws-guests.conf, a directory of sockets a guest of ws's under /run/ws/guests, "+
			"and runs systemd-tmpfiles --create where one is missing or holds another mode or owner.\n\n"+
			"It reads each guest from incus, launches the one that is missing from the image, and edits the keys "+
			"that ws declares where they differ: its limits, its id on the host, its NIC at its address and its disk's "+
			"quota, its handles, the build cache's device and a device for each mirror of WS_REGISTRY. A guest that holds no id takes the lowest free one from 900001, and keeps it. It starts "+
			"a guest that is stopped. A guest of ws's that the list lacks gets a warning, and is never deleted.\n\n"+
			"It fails before it makes or edits any instance where a guest's own values name no slot from 1 to 15, "+
			"where a guest that Incus holds was made at another slot, or where a guest of ws's holds an id out of range "+
			"or another's.\n\n"+
			"It then pushes the host's ws and the guest's own values into each guest where they differ, and runs "+
			"the guest's ws ubuntu guest setup where the guest's own plan finds a change, for up to an hour. "+
			"Where the host's ws names no release, the host's tree in /opt/ws goes too, and the guest's setup runs "+
			"it with --in-place.\n\n"+
			"Last it takes any ACL off the bridge, as each guest's NIC holds its own by then.",
		func(ctx context.Context, out effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			links, err := registryHandles(p.Machine, v.Registry)
			if err != nil {
				return nil, err
			}
			return incus.Guests(ctx, p.Machine, v.Incus.Guests, p.Version, out, links...)
		})
}

// registryHandles returns the handle of the build cache, then of each mirror of reg at the port that
// the mirror's unit holds.
func registryHandles(m effect.Machine, reg values.Registry) ([]handles.Handle, error) {
	file, err := registry.Ports(m, reg)
	if err != nil {
		return nil, err
	}
	hs := []handles.Handle{handles.RegistryCache}
	for _, mir := range file.Mirror {
		hs = append(hs, handles.Mirror(mir.Number()))
	}
	return hs, nil
}

// incusObject returns a command of incus's that settles the object that obj gives for the host's
// values, with --check.
func incusObject(p enginecli.Env, use, short, long string, obj func(values.Incus) resource.Resource) *cobra.Command {
	return procedure(use, short, long, func(_ context.Context, _ effect.Out) ([]resource.Resource, error) {
		v, err := values.LoadHost(p.Machine, hostVars)
		if err != nil {
			return nil, err
		}
		return []resource.Resource{obj(v.Incus)}, nil
	})
}
