package tailscale

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/tailnet"
)

// netfilterOff is tailscaled's NetfilterMode for --netfilter-mode=off.
const netfilterOff = 0

// node is what the node holds now.
type node struct {
	installed bool
	status    tailnet.Status
	prefs     tailnet.Prefs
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
	out, runErr := m.Run(ctx, binary, "status", "--json")
	if runErr != nil {
		runErr = fmt.Errorf("tailscale status: %w", runErr)
	}
	var err error
	if n.status, err = tailnet.ParseStatus(out, runErr); err != nil {
		return node{}, err
	}
	out, err = m.Run(ctx, binary, "debug", "prefs")
	if err != nil {
		return node{}, fmt.Errorf("tailscale debug prefs: %w", err)
	}
	if n.prefs, err = tailnet.ParsePrefs(out); err != nil {
		return node{}, err
	}
	if n.prefs.NetfilterMode == nil {
		return node{}, errors.New("tailscale debug prefs lacks NetfilterMode")
	}
	return n, nil
}

// joined reports whether the node is up under the tag, which the up command's key sets.
func (n node) joined() bool {
	return n.installed && n.status.BackendState == tailnet.Running && slices.Contains(n.status.Self.Tags, tailnet.HostTag) &&
		slices.Equal(n.prefs.AdvertiseTags, []string{tailnet.HostTag})
}

// differences lists each setting of the node that is not the role's, said as a reason. The routes
// are the prefixes that the node should advertise beside exitRoutes, in any order. A node that is
// not installed or not joined has no setting to compare, and says why alone.
func (n node) differences(routes []string) []string {
	switch {
	case !n.installed:
		return []string{"tailscale is not installed"}
	case n.status.BackendState != tailnet.Running:
		return []string{"the node is " + n.status.BackendState + ", not Running"}
	case !n.joined():
		return []string{"the node does not hold the tag " + tailnet.HostTag}
	}
	var diff []string
	if *n.prefs.NetfilterMode != netfilterOff {
		diff = append(diff, "netfilter is on")
	}
	if n.prefs.CorpDNS {
		diff = append(diff, "the tailnet's DNS is on")
	}
	if n.prefs.RouteAll {
		diff = append(diff, "the tailnet's routes are on")
	}
	if n.prefs.NoSNAT != nil && *n.prefs.NoSNAT {
		diff = append(diff, "snat-subnet-routes is off")
	}
	if !slices.Equal(sorted(n.prefs.AdvertiseRoutes), sorted(slices.Concat(routes, exitRoutes))) {
		diff = append(diff, "the advertised routes are others")
	}
	if string(n.prefs.AutoUpdate.Apply) != "false" {
		diff = append(diff, "auto-update is not off")
	}
	return diff
}

// sorted is a sorted copy of routes, each once, as the client keeps its own order and each route
// once, and nil where none.
func sorted(routes []string) []string {
	if len(routes) == 0 {
		return nil
	}
	return slices.Compact(slices.Sorted(slices.Values(routes)))
}
