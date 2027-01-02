package incus

import (
	"errors"
	"fmt"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// BridgeName is the bridge that the guests' NICs join.
const BridgeName = "incusbr0"

var bridgeKind = object.Kind{
	Noun:   "network",
	List:   []string{"network", "list"},
	Create: []string{"network", "create", object.NameArg},
	Edit:   []string{"network", "edit", object.NameArg},
	Keys:   []string{"description", "config"},
}

// guestDNS are the resolvers that the bridge's DHCP hands to the guests. They are public, as the
// guests' egress ACL drops what goes to a private one.
const guestDNS = "9.9.9.9,1.1.1.1"

// Bridge is the managed bridge of the guests, whose DHCP hands out guestDNS, not the host's
// resolvers. It holds no ACL of ws's: each guest's NIC holds its own. A drop in the network's chain
// would end a packet that the NIC's ACL allows. A name that another network holds is refused, as an
// edit would turn it into the guests'. So is a changed subnet while an instance is on the bridge
// (refuseMovedBridge).
func Bridge(m effect.Machine, v values.Incus) object.Object {
	return object.Object{
		M: m, Kind: bridgeKind, Name: BridgeName, Args: []string{"--type", "bridge"},
		Want: map[string]any{
			"description": "ws's bridge for the guests",
			"config": map[string]any{
				"ipv4.address":    v.Bridge().String(),
				"ipv4.nat":        "true",
				"ipv6.address":    "none",
				"dns.nameservers": guestDNS,
			},
		},
		Check: func(have map[string]any) error {
			if have["managed"] != true || have["type"] != "bridge" {
				return errors.New("is no managed bridge: remove the network by hand")
			}
			return refuseMovedBridge(have, v.Bridge().String())
		},
	}
}

// refuseMovedBridge refuses to move the bridge to the address want while an instance joins it. Each
// guest's and fork's NIC holds an address of the old subnet, which the new one would cut off. A
// profile holds no address, so it moves with the bridge.
func refuseMovedBridge(have map[string]any, want string) error {
	config, _ := have["config"].(map[string]any)
	held, _ := config["ipv4.address"].(string)
	if held == "" || held == want {
		return nil
	}
	var names []string
	users, _ := have["used_by"].([]any)
	for _, u := range users {
		path, _ := u.(string)
		path, _, _ = strings.Cut(path, "?")
		if name, ok := strings.CutPrefix(path, "/1.0/instances/"); ok {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	return fmt.Errorf("holds %s, not WS_SLOT's %s, and these instances join it: %s. Set the old WS_SLOT, "+
		"or take each guest out of WS_INCUS_GUESTS and run ws ubuntu host guests remove, which removes its forks too",
		held, want, strings.Join(names, ", "))
}
