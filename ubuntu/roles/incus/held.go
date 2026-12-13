package incus

import (
	"context"
	"errors"
	"io/fs"
	"net/netip"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// Socket is Incus's own socket, which exists once its packages are in.
const Socket = "/var/lib/incus/unix.socket"

// Held reads what Incus holds of the bridge's addresses: every NIC's, a fork's too, and each guest
// of ws's by its name, as Place takes them. Before Incus is in, a first run's, it holds nothing.
func Held(ctx context.Context, m effect.Machine) (values.Held, error) {
	if _, err := m.Stat(Socket); errors.Is(err, fs.ErrNotExist) {
		return values.Held{}, nil
	}
	all, err := Instances(ctx, m)
	if err != nil {
		return values.Held{}, err
	}
	held := values.Held{Guests: map[string]netip.Addr{}}
	for _, i := range all {
		for name, dev := range i.ExpandedDevices {
			ip, err := netip.ParseAddr(dev["ipv4.address"])
			if dev["type"] != "nic" || err != nil {
				continue
			}
			held.Taken = append(held.Taken, ip)
			_, fork := i.Config[handles.ParentKey]
			if name == "eth0" && !fork && slices.Contains(i.Profiles, ProfileName) {
				held.Guests[i.Name] = ip
			}
		}
	}
	return held, nil
}
