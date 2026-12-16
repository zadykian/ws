package kind

import (
	"cmp"
	"errors"
	"fmt"
	"net/netip"
	"path"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/route"
	"github.com/zadykian/ws/engine/core/resource/ufw"
)

// ufwRule is one rule of a ufw state, in ufw.Rule's fields.
type ufwRule struct {
	// Action is what ufw does with the rule's packets, as "allow".
	Action string `toml:"action"`
	// Proto is the rule's protocol.
	Proto string `toml:"proto"`
	// To is the address that the packets go to, any where unset.
	To string `toml:"to"`
	// ToPort is the port that they go to, any where unset.
	ToPort string `toml:"to_port"`
	// From is the address that they come from, any where unset.
	From string `toml:"from"`
	// FromPort is the port that they come from, any where unset.
	FromPort string `toml:"from_port"`
	// Dir is the packets' direction, "in" or "out".
	Dir string `toml:"dir"`
	// Interface is the interface that the packets come in on. A route rule takes it.
	Interface string `toml:"interface"`
	// Out makes the rule route: what comes in on Interface from From may go out by Out, or by any
	// interface where Out is "any". A route rule takes action, interface, out and from alone.
	Out string `toml:"out"`
}

// rule returns the rule of ufw's that r gives, with the state's comment.
func (r ufwRule) rule(comment string) (ufw.Rule, error) {
	if r.Out == "" {
		return ufw.Rule{Action: r.Action, Proto: r.Proto, To: cmp.Or(r.To, "any"), ToPort: cmp.Or(r.ToPort, "any"),
			From: cmp.Or(r.From, "any"), FromPort: cmp.Or(r.FromPort, "any"), Dir: r.Dir, Interface: r.Interface,
			Comment: comment}, nil
	}
	switch {
	case r.Interface == "":
		return ufw.Rule{}, errors.New("a route rule takes interface, where its packets come in")
	case r.Proto != "" || r.To != "" || r.ToPort != "" || r.FromPort != "" || r.Dir != "":
		// ufw.Route fixes these, and Parse reads its rules back in that form alone.
		return ufw.Rule{}, errors.New("a route rule takes action, interface, out and from alone")
	}
	if r.Out == "any" {
		return ufw.RouteIn(r.Action, r.Interface, cmp.Or(r.From, "any"), comment), nil
	}
	return ufw.Route(r.Action, r.Interface, r.Out, cmp.Or(r.From, "any"), comment), nil
}

// ufwState is the ufw rules that carry Comment, which the state owns: those in Rules are added,
// and the others deleted.
type ufwState struct {
	// Comment marks the rules of the state.
	Comment string `toml:"comment"`
	// Owns narrows the rules of Comment that the state owns to those whose fields, by their keys
	// in a rule, hold these values, "any" standing for any address. A rule made by hand with the
	// comment, in another shape, then stays.
	Owns map[string]string `toml:"owns"`
	// Rules are the rules that the state adds.
	Rules []ufwRule `toml:"rules"`
}

func (s ufwState) resource(e Env) (resource.Resource, error) {
	if s.Comment == "" {
		return nil, errors.New("a ufw state takes a comment, which marks the rules it owns")
	}
	rules := make([]ufw.Rule, 0, len(s.Rules))
	for i, r := range s.Rules {
		rule, err := r.rule(s.Comment)
		if err == nil {
			err = rule.Valid()
		}
		if err != nil {
			return nil, fmt.Errorf("rule %d: %w", i+1, err)
		}
		rules = append(rules, rule)
	}
	owns, err := s.owns()
	if err != nil {
		return nil, err
	}
	return ufw.Rules{M: e.M, Comment: s.Comment, Want: rules, Owns: owns}, nil
}

// routesState refuses a route that Pool or Net would overlap, before a program takes them
// (route.Clear).
type routesState struct {
	// Pool is a network, in CIDR form, that no route of the moment may overlap, but for an on-link
	// route of the main table. Left out, the state checks Net alone.
	Pool string `toml:"pool"`
	// Net is a network, in CIDR form, that Interface alone may route.
	Net string `toml:"net"`
	// Interface is the network interface that routes Net. A routes state takes it.
	Interface string `toml:"interface"`
	// Hint ends the refusal: how to clear the overlap, as the run cannot.
	Hint string `toml:"hint"`
}

func (s routesState) resource(e Env) (resource.Resource, error) {
	var pool netip.Prefix
	if s.Pool != "" {
		var err error
		if pool, err = netip.ParsePrefix(s.Pool); err != nil {
			return nil, fmt.Errorf("pool: %w", err)
		}
	}
	own, err := netip.ParsePrefix(s.Net)
	if err != nil {
		return nil, fmt.Errorf("net: %w", err)
	}
	if s.Interface == "" {
		return nil, errors.New("a routes state takes interface, the device that routes net")
	}
	return route.Clear{M: e.M, Pool: pool, Net: own, Interface: s.Interface, Hint: s.Hint}, nil
}

// addrState refuses an interface that lacks an address, which the run cannot move (route.Addr).
type addrState struct {
	// Interface is the network interface that must hold Want. An addr state takes it.
	Interface string `toml:"interface"`
	// Want is the address, with its prefix length, that Interface must hold.
	Want string `toml:"want"`
	// Hint ends the refusal: how to give Interface its address, as the run cannot.
	Hint string `toml:"hint"`
}

func (s addrState) resource(_ Env) (resource.Resource, error) {
	want, err := netip.ParsePrefix(s.Want)
	if err != nil {
		return nil, fmt.Errorf("want: %w", err)
	}
	if s.Interface == "" {
		return nil, errors.New("an addr state takes interface")
	}
	return route.Addr{Interface: s.Interface, Want: want, Hint: s.Hint}, nil
}

// runState runs Command as User where something is to do. A procedure that stays a command of ws
// runs through it, with that command's own check.
type runState struct {
	// User is the account that Command runs as. On Linux it takes root alone, and the command gets
	// root's HOME without the caller's session. No run reads root's session, and dotnet fails on a
	// missing runtime directory. On macOS the command runs as the user bare, as root by sudo, or as
	// another user by root's sudo.
	User string `toml:"user"`
	// Command is the argv to run. One whose program is not ws's own, as self names it, gets no
	// variable that the side hides. So an installer, which runs code the run fetched, finds no
	// token there to log or pass on.
	Command []string `toml:"command"`
	// Creates runs Command where a path of these is missing. A run takes exactly one of creates
	// and check.
	Creates []string `toml:"creates"`
	// Check runs Command where it exits other than 0, run as User too. On macOS it runs as ws's
	// own user, whatever User, so that a read asks no password (run.go).
	Check []string `toml:"check"`
	// Prints makes Check hold where its output, white space at its ends aside, is Prints, whatever
	// its exit status, as systemctl is-enabled exits 1 on a masked unit. It goes with check.
	Prints string `toml:"prints"`
	// Path holds directories that the command and its check find before the system's PATH. An
	// installer that puts its tool in one warns where PATH lacks it.
	Path []string `toml:"path"`
}

func (s runState) resource(e Env) (resource.Resource, error) {
	if err := checkUser("user", s.User); err != nil {
		return nil, err
	}
	if e.System == Linux && s.User != "root" {
		return nil, fmt.Errorf("user %q: ws runs a command as root alone on Linux", s.User)
	}
	if len(s.Command) == 0 || s.Command[0] == "" {
		return nil, errors.New("a run state takes a command")
	}
	if (len(s.Creates) == 0) == (len(s.Check) == 0) {
		return nil, errors.New("a run state takes exactly one of creates and check")
	}
	if len(s.Check) > 0 && s.Check[0] == "" {
		return nil, errors.New("check names no command")
	}
	if s.Prints != "" && len(s.Check) == 0 {
		return nil, errors.New("prints goes with check")
	}
	for _, p := range s.Creates {
		if !path.IsAbs(p) || path.Clean(p) != p {
			return nil, fmt.Errorf("creates: %q is not a clean absolute path", p)
		}
	}
	for _, p := range s.Path {
		if !path.IsAbs(p) || path.Clean(p) != p || strings.Contains(p, ":") {
			return nil, fmt.Errorf("path: %q is not a clean absolute path free of ':'", p)
		}
	}
	return runAs{m: e.M, out: e.Out, sys: e.System, self: e.User, ws: e.Self, hidden: e.Hidden, s: s}, nil
}

// runAs is a run state's resource.
type runAs struct {
	m   effect.Machine
	out effect.Out
	sys System
	// self is the account that ws runs as on the Mac.
	self string
	// ws is the path of the ws that runs the units, whose commands keep the hidden names.
	ws     string
	hidden []string
	s      runState
}
