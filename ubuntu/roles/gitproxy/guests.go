// Package gitproxy is the gitproxy role: a git proxy a guest, which adds the host's tokens to the
// guest's calls to GitHub. Its daemon is in daemon.
package gitproxy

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

// unitsDir holds the units' files, their drop-ins, and socketsWants, a link to each socket that
// boot starts.
const (
	unitsDir     = "/etc/systemd/system"
	socketsWants = unitsDir + "/sockets.target.wants"
)

// GuestName is the form of a guest's name, as values checks it, which an instance must have to
// stand for a guest.
var GuestName = regexp.MustCompile(`^[a-z]([a-z0-9-]*[a-z0-9])?$`)

// Socket is the unit of the guest name's socket, and Service its git proxy's.
func Socket(name string) string { return "ws-git-proxy@" + name + ".socket" }

// Service is the unit of the guest name's git proxy.
func Service(name string) string { return "ws-git-proxy@" + name + ".service" }

// Guests are each guest's socket, enabled and running, and the socket of a guest that guests lacks,
// stopped and disabled.
func Guests(m effect.Machine, u effect.Units, guests []string) ([]resource.Resource, error) {
	var rs []resource.Resource
	for _, g := range guests {
		rs = append(rs, systemd.Unit{M: m, U: u, Name: Socket(g), Enabled: true, Run: systemd.Running})
	}
	gone, err := goneGuests(m, guests)
	if err != nil {
		return nil, err
	}
	for _, g := range gone {
		rs = append(rs, systemd.Unit{M: m, U: u, Name: Socket(g), Disabled: true, Run: systemd.Stopped},
			systemd.Unit{M: m, U: u, Name: Service(g), Run: systemd.Stopped})
	}
	return rs, nil
}

// StopGuest disables and stops the guest name's socket and its git proxy, as before its directory
// of sockets goes.
func StopGuest(ctx context.Context, u effect.Units, name string) error {
	if err := u.Disable(ctx, Socket(name)); err != nil {
		return err
	}
	if err := u.Stop(ctx, Socket(name)); err != nil {
		return err
	}
	return u.Stop(ctx, Service(name))
}

// goneGuests are the guests whose socket boot starts, but that guests lacks.
func goneGuests(m effect.Machine, guests []string) ([]string, error) {
	wants, err := m.ReadDir(socketsWants)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var gone []string
	for _, w := range wants {
		name, ok := strings.CutPrefix(w, "ws-git-proxy@")
		if !ok {
			continue
		}
		if name, ok = strings.CutSuffix(name, ".socket"); ok && GuestName.MatchString(name) && !slices.Contains(guests, name) {
			gone = append(gone, name)
		}
	}
	return gone, nil
}
