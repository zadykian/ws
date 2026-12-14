package vpn

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// Seen is what the Mac shows the user of the VPN's profiles, with no sudo: profiles' list and
// scutil's VPN services. Either may miss a System profile, so a profile counts where either names it.
type Seen struct {
	profiles, services string
}

// Present reads the profiles and the services as the user.
func Present(ctx context.Context, m effect.Machine) (Seen, error) {
	profiles, err := m.Run(ctx, "profiles", "list")
	if err != nil {
		return Seen{}, fmt.Errorf("cannot list the profiles by profiles list: %w", err)
	}
	services, err := m.Run(ctx, "scutil", "--nc", "list")
	if err != nil {
		return Seen{}, fmt.Errorf("cannot list the VPN's services by scutil --nc list: %w", err)
	}
	return Seen{string(profiles), string(services)}, nil
}

// Holds reports whether the profile of the server called name stands: profiles names its
// identifier as a word, or scutil its service, in quotes.
func (s Seen) Holds(name string) bool {
	return slices.Contains(strings.Fields(s.profiles), Identifier(name)) ||
		strings.Contains(s.services, `"`+Service(name)+`"`)
}

// Uninstall takes the profile of the server called name off the Mac, by sudo, where it stands, and
// reports whether it did. With no profile it asks no password. again is the command that runs it
// again.
func Uninstall(ctx context.Context, m effect.Machine, name, again string) (bool, error) {
	seen, err := Present(ctx, m)
	if err != nil || !seen.Holds(name) {
		return false, err
	}
	// As root with no -user, profiles takes a System profile.
	if err := m.Pass(ctx, true, "profiles", "remove", "-identifier", Identifier(name)); err != nil {
		return false, fmt.Errorf("profiles remove of %s: %w: run %s again", Identifier(name), err, again)
	}
	if seen, err = Present(ctx, m); err != nil {
		return true, err
	}
	if seen.Holds(name) {
		return true, fmt.Errorf("%s or the VPN %q still stands after its removal: remove it in System Settings "+
			"› General › Device Management, or the VPN under VPN", Identifier(name), Service(name))
	}
	return true, nil
}
