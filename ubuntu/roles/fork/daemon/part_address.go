package daemon

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"

	"github.com/zadykian/ws/ubuntu/handles"
)

// nic is the device of an instance's port on the bridge.
const nic = "eth0"

// addressPart names a fork's port at the copy, as one with its parent's name cannot start beside
// it. It drops the parent's address and its route in the host's slot. It gives the fork a free
// address of the bridge at each start, and frees it at each stop.
func addressPart(s *Service) Part {
	return Part{
		Name: "address",
		Copy: func(_ context.Context, plan *CopyPlan, f Fork) error {
			plan.Set(nic, "host_name", handles.ForkPort(f.ID))
			plan.Set(nic, "ipv4.address", "")
			plan.Set(nic, "ipv4.routes", "")
			return nil
		},
		Starting: func(ctx context.Context, f Fork) error { return s.giveAddress(ctx, f.Name) },
		Stopped: func(ctx context.Context, f Fork) error {
			_, err := incus(ctx, s.M, editLimit, "config", "device", "unset", f.Name, nic, "ipv4.address")
			return err
		},
	}
}

// giveAddress sets the stopped fork's address where its NIC holds none. It takes the highest host
// address of the bridge that is not the bridge's, a listed guest's, or one that any NIC holds. One
// lock picks and sets it, so two starts never take one address.
func (s *Service) giveAddress(ctx context.Context, name string) error {
	s.addrMu.Lock()
	defer s.addrMu.Unlock()
	all, err := Instances(ctx, s.M)
	if err != nil {
		return err
	}
	limits := s.Limits()
	held := map[netip.Addr]bool{limits.Bridge.Addr(): true}
	for _, a := range limits.Reserved {
		held[a] = true
	}
	for _, i := range all {
		for _, dev := range i.ExpandedDevices {
			addr, err := netip.ParseAddr(dev["ipv4.address"])
			if dev["type"] != "nic" || err != nil {
				continue
			}
			if i.Name == name {
				return nil
			}
			held[addr] = true
		}
	}
	addr, err := freeAddress(limits.Bridge, held)
	if err != nil {
		return err
	}
	_, err = incus(ctx, s.M, editLimit, "config", "device", "set", name, nic, "ipv4.address="+addr.String())
	return err
}

// freeAddress returns the highest host address of the bridge's subnet that held lacks. A host's run
// gives a new guest the lowest free from .10, so the two meet only once the bridge is full.
func freeAddress(bridge netip.Prefix, held map[netip.Addr]bool) (netip.Addr, error) {
	subnet := bridge.Masked()
	if !subnet.Addr().Is4() || subnet.Bits() > 30 {
		return netip.Addr{}, fmt.Errorf("the bridge %s holds no subnet of IPv4 hosts", bridge)
	}
	b := subnet.Addr().As4()
	binary.BigEndian.PutUint32(b[:], binary.BigEndian.Uint32(b[:])|(1<<(32-subnet.Bits())-1))
	for a := netip.AddrFrom4(b).Prev(); a != subnet.Addr(); a = a.Prev() {
		if !held[a] {
			return a, nil
		}
	}
	return netip.Addr{}, errors.New("every address of the bridge is held: stop or remove a fork")
}
