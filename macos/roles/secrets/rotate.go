package secrets

import (
	"context"
	"fmt"

	"filippo.io/age"
)

// Send gives the host of server the fleet identities ids, the new one first. Rotate calls it.
type Send func(ctx context.Context, server string, ids []*age.X25519Identity) error

// Rotate gives the fleet a new key after the removal of removed, whose host may keep the old one.
// It sends each server of servers the new key beside the old, so that a host opens main on either
// side of the landing. Then it seals the new key in fleet.age, makes it fnox.toml's recipient
// fleet, encrypts the shared values again, and lands the change. A server that send fails on is
// unreached: its host opens no shared value once the change lands, until enroll sends the key.
func (h HostKeys) Rotate(ctx context.Context, a Age, removed string, send Send, servers []string) (unreached []string, err error) {
	c, err := OpenChange(ctx, h.M, h.Getenv, h.KeyFile, "")
	if err != nil {
		return nil, err
	}
	defer c.Close(ctx)
	old, err := c.Fleet(a)
	if err != nil {
		return nil, err
	}
	fresh, err := c.NewFleet(a)
	if err != nil {
		return nil, err
	}
	for _, s := range servers {
		if err := send(ctx, s, []*age.X25519Identity{fresh, old}); err != nil {
			_, _ = fmt.Fprintf(h.Out, "cannot send %s the new fleet key: %v\n", s, err)
			unreached = append(unreached, s)
		}
	}
	_, err = c.Land(ctx, h.Out, Landing{Topic: "fleet", Title: "chore: give the fleet a new key",
		Body: "After the removal of " + removed + "."})
	return unreached, err
}
