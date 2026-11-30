package plan

import (
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TierNone is the state's tier where no path to ws answers.
const TierNone Tier = "none"

// State is what the daemon writes for status: the way in use and the routes.
type State struct {
	Tier      Tier
	Endpoint  string // host:port, or empty with TierNone
	Interface string
	Since     time.Time // when the way last changed
	Routes    []netip.Prefix
	LeftOut   []netip.Prefix // the networks of routes.d that hold the endpoint
	// Yield is the yield as the routes last took it. Yielded are the -reject routes that the
	// daemon holds once they ran, which a daemon with no network under the yield has none of.
	Yield, Yielded []netip.Prefix
}

// Encode is the state file's text: a key=value line each, the networks joined by spaces.
func (s State) Encode() string {
	return fmt.Sprintf("tier=%s\nendpoint=%s\ninterface=%s\nsince=%d\nroutes=%s\nleft_out=%s\nyield=%s\nyielded=%s\n",
		s.Tier, s.Endpoint, s.Interface, s.Since.Unix(), JoinNets(s.Routes), JoinNets(s.LeftOut), JoinNets(s.Yield),
		JoinNets(s.Yielded))
}

// Took is whether the state shows the yield want taken: its yield is want, and it holds no reject
// that want leaves out. So a reject that a take-back keeps fails it, and so does a state that an
// earlier yield left.
func (s State) Took(want []netip.Prefix) bool {
	return slices.Equal(s.Yield, want) && !slices.ContainsFunc(s.Yielded, func(y netip.Prefix) bool {
		return !slices.Contains(want, y)
	})
}

// ParseState reads what Encode wrote. It leaves out a line it does not know.
func ParseState(text string) (s State, err error) {
	for _, line := range strings.Split(text, "\n") {
		name, value, _ := strings.Cut(line, "=")
		switch name {
		case "tier":
			s.Tier = Tier(value)
		case "endpoint":
			s.Endpoint = value
		case "interface":
			s.Interface = value
		case "since":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return State{}, fmt.Errorf("state: since is '%s'", value)
			}
			s.Since = time.Unix(n, 0)
		case "routes", "left_out", "yield", "yielded":
			var nets []netip.Prefix
			for _, each := range strings.Fields(value) {
				p, err := netip.ParsePrefix(each)
				if err != nil {
					return State{}, fmt.Errorf("state: %s holds '%s'", name, each)
				}
				nets = append(nets, p)
			}
			switch name {
			case "routes":
				s.Routes = nets
			case "left_out":
				s.LeftOut = nets
			case "yield":
				s.Yield = nets
			default:
				s.Yielded = nets
			}
		}
	}
	return s, nil
}

// JoinNets joins the networks with spaces, as the state file and the log list them.
func JoinNets(nets []netip.Prefix) string {
	parts := make([]string, len(nets))
	for i, each := range nets {
		parts[i] = each.String()
	}
	return strings.Join(parts, " ")
}
