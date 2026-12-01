package aptcache

import (
	"context"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/systemd"
)

// socketsWants is the directory of links to the sockets that boot starts.
const socketsWants = "/etc/systemd/system/sockets.target.wants"

const socketPrefix = "ws-apt-cache@"

// guestName is the form of a guest's name, as values checks it.
var guestName = regexp.MustCompile(`^[a-z]([a-z0-9-]*[a-z0-9])?$`)

// GuestSocket is the unit of the guest name's socket, and GuestProxy its proxy's.
func GuestSocket(name string) string { return socketPrefix + name + ".socket" }

// GuestProxy is the unit of the guest name's proxy to acng.
func GuestProxy(name string) string { return socketPrefix + name + ".service" }

// Guests are each guest's socket, enabled and running, and the socket of a guest that guests lacks,
// stopped and disabled.
func Guests(m effect.Machine, u effect.Units, guests []string) ([]resource.Resource, error) {
	var rs []resource.Resource
	for _, g := range guests {
		rs = append(rs, systemd.Unit{M: m, U: u, Name: GuestSocket(g), Enabled: true, Run: systemd.Running})
	}
	gone, err := goneGuests(m, guests)
	if err != nil {
		return nil, err
	}
	for _, g := range gone {
		rs = append(rs, systemd.Unit{M: m, U: u, Name: GuestSocket(g), Disabled: true, Run: systemd.Stopped},
			systemd.Unit{M: m, U: u, Name: GuestProxy(g), Run: systemd.Stopped})
	}
	return rs, nil
}

// StopGuest disables and stops the guest name's socket and its proxy, as before its directory of
// sockets goes.
func StopGuest(ctx context.Context, u effect.Units, name string) error {
	if err := u.Disable(ctx, GuestSocket(name)); err != nil {
		return err
	}
	if err := u.Stop(ctx, GuestSocket(name)); err != nil {
		return err
	}
	return u.Stop(ctx, GuestProxy(name))
}

// goneGuests are the guests whose socket boot starts, but that guests lacks.
func goneGuests(m effect.Machine, guests []string) ([]string, error) {
	wants, err := m.ReadDir(socketsWants)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var gone []string
	for _, w := range wants {
		name, ok := strings.CutPrefix(w, socketPrefix)
		if !ok {
			continue
		}
		if name, ok = strings.CutSuffix(name, ".socket"); ok && guestName.MatchString(name) && !slices.Contains(guests, name) {
			gone = append(gone, name)
		}
	}
	return gone, nil
}
