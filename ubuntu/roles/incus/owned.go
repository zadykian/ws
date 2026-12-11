package incus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// Owned mends the sets of the host's tables. owned4 holds each guest's addresses and port, and vpn4
// the address of the guest of WS_IKEWARD_VIA_HOST. A fork's elements are the fork service's alone.
// So this leaves each at a fork's address, in owned4 at its port too, and takes out any other. The
// table's file fills the sets as it loads, so this finds a hand edit. A table that is not loaded
// fails the run, as the unit of the table comes first.
type Owned struct {
	M      effect.Machine
	Guests []values.Guest
}

// HostSet is a set of the host's tables, by its family, table and name.
type HostSet struct{ family, table, name string }

// Owned4 holds an address with the port that carries it, and VPN4 an address that passes out the
// VPN. The fork service writes its forks' elements by them, so that this finds them as its own.
var (
	Owned4 = HostSet{"bridge", "ws_sources", "owned4"}
	VPN4   = HostSet{"ip", "ws_guest_out", "vpn4"}
)

func (s HostSet) String() string { return s.family + " " + s.table + " " + s.name }

// Element is a member of owned4 as nft prints and takes it: the address, then the port in quotes.
func Element(address, port string) string { return address + ` . "` + port + `"` }

// ForkSource returns the address that a fork's NIC holds and the port that its id names, its
// element of owned4. ok is false for a guest, and for a fork with no address or no id.
func ForkSource(i Instance) (address, port string, ok bool) {
	address = i.ExpandedDevices["eth0"]["ipv4.address"]
	id, err := strconv.Atoi(i.Config[handles.IDKey])
	if i.Config[handles.ParentKey] == "" || address == "" || err != nil || id == 0 {
		return "", "", false
	}
	return address, handles.ForkPort(id), true
}

// held returns the elements that the set holds, as Element writes those of owned4, and as plain
// addresses those of vpn4.
func (o Owned) held(ctx context.Context, set HostSet) ([]string, error) {
	out, err := o.M.Run(ctx, "nft", "-j", "list", "set", set.family, set.table, set.name)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Nftables []struct {
			Set *struct {
				Elem []json.RawMessage `json:"elem"`
			} `json:"set"`
		} `json:"nftables"`
	}
	if err := json.NewDecoder(bytes.NewReader(out)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("nft list set %s: its output is no JSON of a set: %w", set.name, err)
	}
	var held []string
	for _, item := range doc.Nftables {
		if item.Set == nil {
			continue
		}
		for _, raw := range item.Set.Elem {
			e, err := parseElement(set, raw)
			if err != nil {
				return nil, fmt.Errorf("nft list set %s: %w", set.name, err)
			}
			held = append(held, e)
		}
	}
	return held, nil
}

// parseElement reads an element of owned4, an address and a port, or of vpn4, an address.
func parseElement(set HostSet, raw json.RawMessage) (string, error) {
	if set == VPN4 {
		var addr string
		if err := json.Unmarshal(raw, &addr); err != nil {
			return "", fmt.Errorf("an element that is no address: %s", raw)
		}
		return addr, nil
	}
	var e struct {
		Concat []string `json:"concat"`
	}
	if err := json.Unmarshal(raw, &e); err != nil || len(e.Concat) != 2 {
		return "", fmt.Errorf("an element of %d parts, not an address and a port", len(e.Concat))
	}
	return Element(e.Concat[0], e.Concat[1]), nil
}

// Plan plans, for each set, one change to add the missing elements and one to destroy the others,
// but a fork's. It reads the sets before the instances, so an element that a fork's start adds after
// its read stays. A destroy passes where a stop took one first.
func (o Owned) Plan(ctx context.Context) ([]resource.Change, error) {
	held := map[HostSet][]string{}
	for _, set := range []HostSet{Owned4, VPN4} {
		h, err := o.held(ctx, set)
		if err != nil {
			return nil, err
		}
		held[set] = h
	}
	all, err := Instances(ctx, o.M)
	if err != nil {
		return nil, err
	}
	forks, wanted := forkAddresses(all), o.wanted()
	var changes []resource.Change
	for _, set := range []HostSet{Owned4, VPN4} {
		want := wanted[set]
		add := slices.DeleteFunc(slices.Clone(want), func(e string) bool { return ofFork(forks, e) || slices.Contains(held[set], e) })
		drop := slices.DeleteFunc(slices.Clone(held[set]), func(e string) bool { return ofFork(forks, e) || slices.Contains(want, e) })
		if len(add) > 0 {
			changes = append(changes, setElements{o.M, "add", set, add})
		}
		if len(drop) > 0 {
			changes = append(changes, setElements{o.M, "destroy", set, drop})
		}
	}
	return changes, nil
}

// wanted returns each set's elements: the guests' sources, and the private guest's address.
func (o Owned) wanted() map[HostSet][]string {
	want := map[HostSet][]string{Owned4: nil, VPN4: nil}
	for _, g := range o.Guests {
		for _, src := range g.Sources() {
			want[Owned4] = append(want[Owned4], Element(src.Address, src.Port))
		}
		if g.ViaHost() {
			want[VPN4] = append(want[VPN4], g.Address)
		}
	}
	return want
}

// forkAddresses returns each address that a fork's NIC holds, with the port that its id names. The
// fork service alone adds and destroys their elements, by its own rule for vpn4.
func forkAddresses(all []Instance) map[string]string {
	addrs := map[string]string{}
	for _, i := range all {
		if addr, port, ok := ForkSource(i); ok {
			addrs[addr] = port
		}
	}
	return addrs
}

// ofFork reports whether e is a fork's: in vpn4 by its address, and in owned4 by its port too. A
// stale port at the address would let the fork that takes that port again send from it.
func ofFork(forks map[string]string, e string) bool {
	addr, _, owned := strings.Cut(e, " ")
	port, ok := forks[addr]
	return ok && (!owned || e == Element(addr, port))
}

// setElements adds elements to a set, or destroys them.
type setElements struct {
	m        effect.Machine
	verb     string
	set      HostSet
	elements []string
}

func (c setElements) String() string {
	return fmt.Sprintf("%s the elements of the set %s of the table %s: %s", c.verb, c.set.name, c.set.table, strings.Join(c.elements, ", "))
}

func (c setElements) Apply(ctx context.Context) error {
	script := fmt.Sprintf("%s element %s { %s }\n", c.verb, c.set, strings.Join(c.elements, ", "))
	_, err := c.m.RunInput(ctx, []byte(script), "nft", "-f", "-")
	return err
}
