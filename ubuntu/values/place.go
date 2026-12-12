package values

import (
	"fmt"
	"net/netip"
	"slices"
)

// firstPick is the last byte from which Place picks a guest's address, .10 as a written guest's
// takes by custom. A fork takes the highest free one, so the two meet only once the bridge is full.
const firstPick = 10

// Held is what Incus holds of the bridge's addresses: each guest of ws's by its name, and every
// address that a NIC holds, a fork's too.
type Held struct {
	Guests map[string]netip.Addr
	Taken  []netip.Addr
}

// Place returns the list with each left-out address filled, in the list's order. A written address
// stays. A guest that Incus holds keeps its NIC's address, as its seed keeps its routed address,
// and Place refuses another guest that writes that address. A new guest takes the lowest address
// from .10 that no NIC, written address or earlier pick holds, and is marked Picked. Incus's NIC
// keeps the address once the guest is made, so every unit that reads the list before then gives
// the same address.
func (i Incus) Place(h Held) (Incus, error) {
	bridge, err := netip.ParsePrefix(i.BridgeAddress)
	if err != nil {
		return Incus{}, fmt.Errorf("WS_INCUS_BRIDGE_ADDRESS %q: %w", i.BridgeAddress, err)
	}
	guests := slices.Clone(i.Guests)
	used := map[netip.Addr]bool{bridge.Addr(): true}
	lasts := map[byte]bool{}
	writer := map[netip.Addr]string{}
	for _, a := range h.Taken {
		used[a] = true
	}
	for _, g := range guests {
		if ip, err := netip.ParseAddr(g.Address); err == nil {
			used[ip], lasts[ip.As4()[3]], writer[ip] = true, true, g.Name
		}
	}
	for n, g := range guests {
		if g.Address != "" {
			continue
		}
		ip, held := h.Guests[g.Name]
		if held {
			if other, ok := writer[ip]; ok {
				return Incus{}, fmt.Errorf("WS_INCUS_GUESTS: %s writes %s, which the guest %s holds: write another address", other, ip, g.Name)
			}
		} else if ip, err = pick(bridge, used, lasts); err != nil {
			return Incus{}, fmt.Errorf("WS_INCUS_GUESTS: %w for %s: write one", err, g.Name)
		}
		guests[n].Address, guests[n].picked = ip.String(), !held
		used[ip], lasts[ip.As4()[3]] = true, true
	}
	i.Guests = guests
	if err := guestsCheck(guests, bridge); err != nil {
		return Incus{}, err
	}
	return i, nil
}

// pick returns the lowest address of the bridge from .10 that no one uses, whose last byte no other
// guest's takes and that a guest may hold.
func pick(bridge netip.Prefix, used map[netip.Addr]bool, lasts map[byte]bool) (netip.Addr, error) {
	subnet := bridge.Masked()
	a := subnet.Addr()
	for range firstPick {
		a = a.Next()
	}
	for ; subnet.Contains(a); a = a.Next() {
		if !used[a] && !lasts[a.As4()[3]] && (Guest{Address: a.String()}).addressProblem(bridge) == "" {
			return a, nil
		}
	}
	return netip.Addr{}, fmt.Errorf("no address of %s is free from .%d", subnet, firstPick)
}
