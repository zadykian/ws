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

func newIncusCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("incus", "the incus role's objects, which its units make",
		incusACL(p),
		incusIngress(p),
		incusLVM(p),
		procedure("ashift", "raise the loaded ZFS module's floor of ashift to 12",
			"It writes 12 to zfs_vdev_min_auto_ashift where the module is loaded with less, so that the pool's "+
				"device takes 4 KiB sectors. With no module loaded, the option of /etc/modprobe.d/ws-zfs.conf holds "+
				"as the pool's create loads it.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return []resource.Resource{incus.Ashift(p.Machine)}, nil
			}),
		incusPool(p),
		incusObject(p, "bridge", "make the guests' bridge",
			"It edits only the keys that ws declares: its subnet, its DHCP's resolvers, NAT and no IPv6.",
			func(v values.Incus) resource.Resource { return incus.Bridge(p.Machine, v) }),
		procedure("profile", "make the profiles that each guest and each fork take",
			"It creates the profiles ws and ws-fork, and edits the keys and devices that ws declares. Each gives "+
				"an unprivileged, nested guest an isolated NIC on the bridge, which passes its own address alone, "+
				"with the ACLs, and the disk on the pool. "+
				"A fork's holds no autostart and no snapshot.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return []resource.Resource{incus.Profile(p.Machine), incus.ForkProfile(p.Machine)}, nil
			}),
		incusObject(p, "image", "import the image that the guests launch from",
			"It downloads Ubuntu's root tarball of the pinned release, checked against its SHA-256, and imports it "+
				"under an alias that names the release. Where Incus holds the alias, it does nothing.",
			func(values.Incus) resource.Resource { return incus.Image{M: p.Machine} }),
		incusObject(p, "owned", "fill the host's sets with each guest's address",
			"It fills owned4 of ws_sources with each guest's address and port. It destroys an element that no "+
				"guest holds, and leaves each fork's address to the fork service.",
			func(v values.Incus) resource.Resource { return incus.Owned{M: p.Machine, Guests: v.Guests} }),
		incusGuests(p))
}

func incusACL(p enginecli.Env) *cobra.Command {
	return procedure("acl", "make the egress ACL of the guests",
		"ws-egress drops the private ranges, Azure's platform address and the host's global addresses, and "+
			"allows the rest of IPv4. On a host whose VPN is on, it leaves the ranges of WS_VPN_FLOORS out of "+
			"its drop, so every guest and fork reaches the VPN.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			h, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return []resource.Resource{incus.EgressACL(p.Machine, h.Ikeward.FloorPrefixes())}, nil
		})
}

func incusIngress(p enginecli.Env) *cobra.Command {
	return procedure("ingress", "make the ingress ACL of the guests",
		"It lets the tailnet's range reach each listed guest, and the host reach the whole subnet on every port. "+
			"Each NIC drops the rest. It refuses a changed address of a guest that Incus holds, "+
			"and an address that a fork or another instance holds.",
		func(ctx context.Context, _ effect.Out) ([]resource.Resource, error) {
			h, err := placedHost(ctx, p.Machine)
			if err != nil {
				return nil, err
			}
			acl, err := incus.IngressACL(ctx, p.Machine, h.Incus)
			if err != nil {
				return nil, err
			}
			return []resource.Resource{acl}, nil
		})
}

func incusPool(p enginecli.Env) *cobra.Command {
	return procedure("pool", "make Incus's ZFS pool on ws-pool, the LVM volume beside root, or on WS_INCUS_POOL_SOURCE's device",
		"It creates the pool where Incus holds none, on the device whole. It fails where the pool was made on "+
			"another device, as Incus never moves a pool.",
		func(ctx context.Context, _ effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			source, err := incus.PoolSource(ctx, p.Machine, v.Incus)
			if err != nil {
				return nil, err
			}
			return []resource.Resource{incus.Pool(p.Machine, source)}, nil
		})
}

func incusLVM(p enginecli.Env) *cobra.Command {
	return procedure("lvm", "size root and make ws-pool, the pool's LVM volume, in root's group",
		"It grows root's volume and its ext4 to a quarter of the drive, up to 512 GiB, and makes ws-pool "+
			"of the group's free rest. It never shrinks root, and changes nothing once ws-pool exists or where "+
			"WS_INCUS_POOL_SOURCE is set. It refuses a root on no LVM volume, a group of more than one physical volume, "+
			"and a pool that Incus holds on another device.",
		func(_ context.Context, out effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			if v.Incus.PoolSource != "" {
				out.Say("WS_INCUS_POOL_SOURCE names the pool's device, so root's group stays as it is")
				return nil, nil
			}
			return []resource.Resource{incus.LVM(p.Machine)}, nil
		})
}

func incusGuests(p enginecli.Env) *cobra.Command {
	return procedure("guests", "launch, edit, start and set up each guest of WS_INCUS_GUESTS",
		"A guest keeps its id and the address that its launch gave it, "+
			"the lowest free from .10 where it writes none. A guest of ws's that the list lacks gets a warning, and is never deleted: ws ubuntu host guests "+
			"remove deletes it. Each guest's setup runs where its own plan finds a change, for up to an hour.",
		func(ctx context.Context, out effect.Out) ([]resource.Resource, error) {
			v, err := placedHost(ctx, p.Machine)
			if err != nil {
				return nil, err
			}
			if v, err = sizedHost(ctx, p.Machine, v); err != nil {
				return nil, err
			}
			links, err := registryHandles(p.Machine, v.Registry)
			if err != nil {
				return nil, err
			}
			return incus.Guests(ctx, p.Machine, v.Incus.Guests, p.Version, out, links...)
		})
}

// registryHandles returns the handle of the build cache, then of each mirror of reg at the port
// that the mirror's unit holds.
func registryHandles(m effect.Machine, reg values.Registry) ([]handles.Handle, error) {
	_, numbers, err := registry.Ports(m, reg)
	if err != nil {
		return nil, err
	}
	hs := []handles.Handle{handles.RegistryCache}
	for _, n := range numbers {
		hs = append(hs, handles.Mirror(n))
	}
	return hs, nil
}

// incusObject returns a command of incus's that settles the object that obj gives for the host's
// values, each guest placed, with --check.
func incusObject(p enginecli.Env, use, short, long string, obj func(values.Incus) resource.Resource) *cobra.Command {
	return procedure(use, short, long, func(ctx context.Context, _ effect.Out) ([]resource.Resource, error) {
		v, err := placedHost(ctx, p.Machine)
		if err != nil {
			return nil, err
		}
		return []resource.Resource{obj(v.Incus)}, nil
	})
}
