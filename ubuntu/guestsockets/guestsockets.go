// Package guestsockets keeps the sockets of the services that a host runs for each guest. A listed
// guest's socket is on, and a gone guest's is off.
package guestsockets

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/systemd"
	"github.com/zadykian/ws/ubuntu/values"
)

// wantsDir holds a link to each socket that boot starts, by which a gone guest's is found.
const wantsDir = "/etc/systemd/system/sockets.target.wants"

// Prefix names one service's units, whose instance is the guest's name: ws-ssh-agent stands for
// ws-ssh-agent@GUEST.socket and ws-ssh-agent@GUEST.service.
type Prefix string

// Socket is the unit of the guest's socket.
func (p Prefix) Socket(guest string) string { return string(p) + "@" + guest + ".socket" }

// Service is the unit that the guest's socket starts.
func (p Prefix) Service(guest string) string { return string(p) + "@" + guest + ".service" }

// Units are each guest's socket, enabled and running, then the units of each guest that guests
// lacks, stopped. A gone guest's socket is disabled last: a run that fails before keeps the link,
// by which the next run finds what is left.
func (p Prefix) Units(m effect.Machine, u effect.Units, guests []string) ([]resource.Resource, error) {
	var rs []resource.Resource
	for _, g := range guests {
		rs = append(rs, systemd.Unit{M: m, U: u, Name: p.Socket(g), Enabled: true, Run: systemd.Running})
	}
	enabled, err := p.enabled(m)
	if err != nil {
		return nil, err
	}
	for _, g := range enabled {
		if slices.Contains(guests, g) {
			continue
		}
		rs = append(rs, systemd.Unit{M: m, U: u, Name: p.Socket(g), Run: systemd.Stopped},
			systemd.Unit{M: m, U: u, Name: p.Service(g), Run: systemd.Stopped},
			systemd.Unit{M: m, U: u, Name: p.Socket(g), Disabled: true})
	}
	return rs, nil
}

// Stop stops the guest's socket and its service, then disables the socket, in the order of Units.
// Call it before the guest's directory of sockets goes.
func (p Prefix) Stop(ctx context.Context, u effect.Units, guest string) error {
	if err := u.Stop(ctx, p.Socket(guest)); err != nil {
		return err
	}
	if err := u.Stop(ctx, p.Service(guest)); err != nil {
		return err
	}
	return u.Disable(ctx, p.Socket(guest))
}

// Left reports whether the guest's socket is still enabled, as a Stop that failed leaves it.
func (p Prefix) Left(m effect.Machine, guest string) (bool, error) {
	enabled, err := p.enabled(m)
	return slices.Contains(enabled, guest), err
}

// enabled are the guests whose socket boot starts, sorted.
func (p Prefix) enabled(m effect.Machine) ([]string, error) {
	wants, err := m.ReadDir(wantsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var guests []string
	for _, w := range wants {
		name, ok := strings.CutPrefix(w, string(p)+"@")
		if !ok {
			continue
		}
		if name, ok = strings.CutSuffix(name, ".socket"); ok && values.IsGuestName(name) {
			guests = append(guests, name)
		}
	}
	return guests, nil
}
