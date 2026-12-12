package secrets

import (
	"context"
	"fmt"
	"maps"
	"path"

	"filippo.io/age"

	"github.com/zadykian/ws/macos/values"
)

// Send gives the host of server the fleet identities ids, the new one first. Rotate calls it.
type Send func(ctx context.Context, server string, ids []*age.X25519Identity) error

// Rotate gives the fleet a new key after the removal of removed, whose host may keep the old one.
// It sends each server of servers the new key beside the old, so that a host opens main on either
// side of the landing. Then it seals the new key in fleet.age, makes it fnox.toml's recipient
// fleet, encrypts the shared values again, and lands the change. A server that send fails on is
// unreached: its host opens no shared value once the change lands, until enroll sends the key.
func (h HostKeys) Rotate(ctx context.Context, a Age, removed string, send Send, servers []string) (unreached []string, err error) {
	clone, err := OpenTree(ctx, h.M, h.Getenv, h.KeyFile)
	if err != nil {
		return nil, err
	}
	defer clone.Close(ctx)
	urls, err := clone.OpenPulls(ctx, FleetTopic)
	if err != nil {
		return nil, err
	}
	if len(urls) > 0 {
		return nil, fmt.Errorf("a new fleet key waits in %s: merge or close it before another", values.List(urls))
	}
	files, err := readFiles(h.M, clone.Dir)
	if err != nil {
		return nil, err
	}
	shared, err := Recipients(files[SharedFile], SharedProvider)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", SharedFile, err)
	}
	if shared[FleetLabel] == "" {
		return nil, fmt.Errorf("%s has no recipient %s: run ws macos secrets init first", SharedFile, FleetLabel)
	}
	old, err := OpenFleet(clone, a, h.KeyFile)
	if err != nil {
		return nil, err
	}
	fresh, sealed, err := newFleet(a, shared[NanoLabel], shared[BackupLabel])
	if err != nil {
		return nil, err
	}
	for _, s := range servers {
		if err := send(ctx, s, []*age.X25519Identity{fresh, old}); err != nil {
			_, _ = fmt.Fprintf(h.Out, "cannot send %s the new fleet key: %v\n", s, err)
			unreached = append(unreached, s)
		}
	}
	file := path.Join(clone.Dir, FleetFile)
	if err := h.M.WriteFile(file, sealed, 0o644); err != nil {
		return unreached, fmt.Errorf("cannot write %s: %w", file, err)
	}
	r := maps.Clone(shared)
	r[FleetLabel] = fresh.Recipient().String()
	text, err := WithRecipients(files[SharedFile], SharedProvider, r)
	if err != nil {
		return unreached, fmt.Errorf("%s: %w", SharedFile, err)
	}
	if err := h.M.WriteFile(path.Join(clone.Dir, SharedFile), text, 0o644); err != nil {
		return unreached, fmt.Errorf("cannot write %s: %w", SharedFile, err)
	}
	if err := reencrypt(ctx, clone, Files{SharedFile: text}, []string{SharedFile}); err != nil {
		return unreached, err
	}
	_, err = clone.Land(ctx, h.Out, Change{Topic: FleetTopic, Title: "chore: give the fleet a new key",
		Body: "After the removal of " + removed + ".", Files: []string{SharedFile, FleetFile}})
	return unreached, err
}
