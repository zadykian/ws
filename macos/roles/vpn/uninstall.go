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

// Holds reports whether the profile stands: profiles names its identifier as a word, or scutil its
// service, in quotes.
func (s Seen) Holds() bool {
	return slices.Contains(strings.Fields(s.profiles), Identifier) ||
		strings.Contains(s.services, `"`+Service+`"`)
}

// Uninstall takes the profile off the Mac, by sudo, where it stands, and reports whether it did.
// With no profile it asks no password.
func Uninstall(ctx context.Context, m effect.Machine) (bool, error) {
	seen, err := Present(ctx, m)
	if err != nil || !seen.Holds() {
		return false, err
	}
	// As root with no -user, profiles takes a System profile.
	if err := m.Pass(ctx, true, "profiles", "remove", "-identifier", Identifier); err != nil {
		return false, fmt.Errorf("profiles remove of %s: %w: run ws macos vpn uninstall again", Identifier, err)
	}
	if seen, err = Present(ctx, m); err != nil {
		return true, err
	}
	if seen.Holds() {
		return true, fmt.Errorf("%s or the VPN %q still stands after its removal: remove it in System Settings "+
			"› General › Device Management, or the VPN under VPN", Identifier, Service)
	}
	return true, nil
}
