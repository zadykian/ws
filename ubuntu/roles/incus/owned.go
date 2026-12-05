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

// Owned mends the sets of the host's tables. owned4 holds each guest's and running fork's addresses
// and port, and vpn4 the address of the guest of WS_PRIVATE_NETWORK and its running forks'. It
// takes out an element that none holds. The table's file fills the sets as it loads, so
// this finds a hand edit. A table that is not loaded fails the run, as the unit of the table comes
// first.
type Owned struct {
	M      effect.Machine
	Guests []values.Guest
}

// hostSet is a set of the host's tables, by its family, table and name.
type hostSet struct{ family, table, name string }

// owned4 holds an address with the port that carries it, and vpn4 an address that passes out the VPN.
var (
	owned4 = hostSet{"bridge", "ws_sources", "owned4"}
	vpn4   = hostSet{"ip", "ws_guest_out", "vpn4"}
)

func (s hostSet) String() string { return s.family + " " + s.table + " " + s.name }

// element is a member of owned4 as nft prints and takes it: the address, then the port in quotes.
func element(address, port string) string { return address + ` . "` + port + `"` }

// held returns the elements that the set holds, as element writes those of owned4, and as plain
// addresses those of vpn4.
func (o Owned) held(ctx context.Context, set hostSet) ([]string, error) {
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
func parseElement(set hostSet, raw json.RawMessage) (string, error) {
	if set == vpn4 {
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
	return element(e.Concat[0], e.Concat[1]), nil
}

// Plan plans, for each set, one change to add the missing elements and one to destroy the others.
// An element added after its read of the sets stays. A fork that Incus has yet to run loses those
// its start added, until its Started adds them again. A destroy passes where a stop took one first.
func (o Owned) Plan(ctx context.Context) ([]resource.Change, error) {
	held := map[hostSet][]string{}
	for _, set := range []hostSet{owned4, vpn4} {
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
	wanted := o.wanted(all)
	var changes []resource.Change
	for _, set := range []hostSet{owned4, vpn4} {
		want := wanted[set]
		add := slices.DeleteFunc(slices.Clone(want), func(e string) bool { return slices.Contains(held[set], e) })
		drop := slices.DeleteFunc(slices.Clone(held[set]), func(e string) bool { return slices.Contains(want, e) })
		if len(add) > 0 {
			changes = append(changes, setElements{o.M, "add", set, add})
		}
		if len(drop) > 0 {
			changes = append(changes, setElements{o.M, "destroy", set, drop})
		}
	}
	return changes, nil
}

// wanted returns each set's elements: the guests' sources and the private guest's address, then
// each running fork's, in vpn4 where its root ancestor is the private guest. A fork's port is
// ws-fN by its id, and its address its NIC's.
func (o Owned) wanted(all []Instance) map[hostSet][]string {
	want := map[hostSet][]string{owned4: nil, vpn4: nil}
	private := ""
	for _, g := range o.Guests {
		for _, src := range g.Sources() {
			want[owned4] = append(want[owned4], element(src.Address, src.Port))
		}
		if g.Private() {
			private = g.Name
			want[vpn4] = append(want[vpn4], g.Address)
		}
	}
	parents := map[string]string{}
	for _, i := range all {
		parents[i.Name] = i.Config[handles.ParentKey]
	}
	for _, i := range all {
		id, err := strconv.Atoi(i.Config[handles.IDKey])
		addr := i.ExpandedDevices["eth0"]["ipv4.address"]
		if parents[i.Name] == "" || i.Status != "Running" || err != nil || addr == "" {
			continue
		}
		want[owned4] = append(want[owned4], element(addr, handles.ForkPort(id)))
		if private != "" && rootOf(parents, i.Name) == private {
			want[vpn4] = append(want[vpn4], addr)
		}
	}
	return want
}

// rootOf walks up the parents from name to the instance that names none, its root ancestor. An
// orphan, whose line leaves the list, has none. The walk stops after 16 steps, so a cycle ends.
func rootOf(parents map[string]string, name string) string {
	for range 16 {
		p, listed := parents[name]
		if !listed {
			return ""
		}
		if p == "" {
			return name
		}
		name = p
	}
	return ""
}

// setElements adds elements to a set, or destroys them.
type setElements struct {
	m        effect.Machine
	verb     string
	set      hostSet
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
