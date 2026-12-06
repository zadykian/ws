package tailscale

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/tailnet"
)

// netfilterOff is tailscaled's NetfilterMode for --netfilter-mode=off.
const netfilterOff = 0

// status is the part of `tailscale status --json` that the role reads.
type status struct {
	BackendState string
	Self         struct{ Tags []string }
}

// prefs is the part of `tailscale debug prefs` that the role reads. A pointer finds a field that
// the output lacks, as a setting that is not there is no setting that holds. The output holds the
// node's keys too, and nothing here prints it.
type prefs struct {
	CorpDNS       *bool
	RouteAll      *bool
	NetfilterMode *int
	NoSNAT        *bool
	// AdvertiseRoutes are the prefixes that the node offers the tailnet, null where it offers none.
	AdvertiseRoutes []string
	AdvertiseTags   []string
	AutoUpdate      struct{ Apply json.RawMessage }
}

// node is what the node holds now.
type node struct {
	installed bool
	status    status
	prefs     prefs
}

// read reads the node by m: the client's status and prefs. A client that is not installed reads as
// a node that holds nothing. A client that gives no JSON fails, with no byte of its output.
func read(ctx context.Context, m effect.Machine) (node, error) {
	if _, err := m.Stat(binary); errors.Is(err, fs.ErrNotExist) {
		return node{}, nil
	} else if err != nil {
		return node{}, err
	}
	n := node{installed: true}
	// A client that is logged out may exit non-zero, and say its state in JSON all the same.
	out, runErr := m.Run(ctx, binary, "status", "--json")
	if err := json.Unmarshal(out, &n.status); err != nil {
		return node{}, errors.Join(errors.New("tailscale status --json gave no JSON"), runErr)
	}
	out, err := m.Run(ctx, binary, "debug", "prefs")
	if err != nil {
		return node{}, fmt.Errorf("tailscale debug prefs: %w", err)
	}
	if err := json.Unmarshal(out, &n.prefs); err != nil {
		return node{}, errors.New("tailscale debug prefs gave no JSON")
	}
	if n.prefs.CorpDNS == nil || n.prefs.RouteAll == nil || n.prefs.NetfilterMode == nil {
		return node{}, errors.New("tailscale debug prefs lacks CorpDNS, RouteAll or NetfilterMode")
	}
	return n, nil
}

// joined reports whether the node is up under the tag, which the up command's key sets.
func (n node) joined() bool {
	return n.installed && n.status.BackendState == "Running" && slices.Contains(n.status.Self.Tags, tailnet.HostTag) &&
		slices.Equal(n.prefs.AdvertiseTags, []string{tailnet.HostTag})
}

// differences lists each setting of the node that is not the role's, said as a reason. The route is
// the prefix that the node should advertise, empty where it should advertise none. A node that
// is not installed or not joined has no setting to compare, and says why alone.
func (n node) differences(route string) []string {
	switch {
	case !n.installed:
		return []string{"tailscale is not installed"}
	case n.status.BackendState != "Running":
		return []string{"the node is " + n.status.BackendState + ", not Running"}
	case !n.joined():
		return []string{"the node does not hold the tag " + tailnet.HostTag}
	}
	var diff []string
	if *n.prefs.NetfilterMode != netfilterOff {
		diff = append(diff, "netfilter is on")
	}
	if *n.prefs.CorpDNS {
		diff = append(diff, "the tailnet's DNS is on")
	}
	if *n.prefs.RouteAll {
		diff = append(diff, "the tailnet's routes are on")
	}
	if n.prefs.NoSNAT == nil || !*n.prefs.NoSNAT {
		diff = append(diff, "the node masquerades the subnet routes it serves")
	}
	if !slices.Equal(n.prefs.AdvertiseRoutes, wantRoutes(route)) {
		diff = append(diff, "the advertised routes are others")
	}
	if string(n.prefs.AutoUpdate.Apply) != "false" {
		diff = append(diff, "auto-update is not off")
	}
	return diff
}

// wantRoutes gives the prefixes of a route, and none for an empty route.
func wantRoutes(route string) []string {
	if route == "" {
		return nil
	}
	return []string{route}
}
