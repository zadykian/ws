package secrets

import (
	"context"
	"fmt"

	"filippo.io/age"
)

// Removal is a server that leaves the secrets, by Remove.
type Removal struct {
	// Server is the Mac's name of it. Hostname is its host's, which its label and its deploy key's
	// title are: "" where ssh gave none, and the two stay.
	Server, Hostname string
	// Stays are the servers left, which Send gives the new fleet key.
	Stays []string
	Send  Send
	// Age opens the fleet key by the Nano, and seals the new one.
	Age Age
}

// Send gives the host of server the fleet identities ids, the new one first.
type Send func(ctx context.Context, server string, ids []*age.X25519Identity) error

// Remove takes r's label out of the recipients and gives the fleet a new key, by one pull request,
// then deletes the deploy key titled by the hostname. Each run makes a new key, a rerun too, as
// nothing records that the host lost the old one, and a host may hold it with no label.
//
// A server that Send fails on is unreached: its host opens no shared value once the change lands,
// until enroll sends the key. It gives none where no pull request opened, as main keeps the old key.
// A refusal before the send leaves nothing done.
func (h HostKeys) Remove(ctx context.Context, r Removal) (unreached []string, err error) {
	c, err := OpenChange(ctx, h.M, h.Getenv, h.KeyFile, "")
	if err != nil {
		return nil, err
	}
	defer c.Close(ctx)
	repo := c.clone.Repo
	body := "The fleet's key is new."
	var drop []DeployKey
	if r.Hostname != "" {
		held, err := c.DropLabel(r.Hostname)
		if err != nil {
			return nil, err
		}
		if held {
			body = "The label " + r.Hostname + " is out, and the fleet's key is new."
		} else {
			_, _ = fmt.Fprintf(h.Out, "the secrets' recipients hold no secrets key of %s\n", r.Server)
		}
		// The list needs gh's admin rights, so a login without them stops the removal before it lands.
		keys, err := deployKeys(ctx, h.M, GH, repo.Slug())
		if err != nil {
			return nil, err
		}
		for _, k := range keys {
			if k.Title == r.Hostname {
				drop = append(drop, k)
			}
		}
	}
	old, err := c.Fleet(r.Age)
	if err != nil {
		return nil, err
	}
	fresh, err := c.NewFleet(r.Age)
	if err != nil {
		return nil, err
	}
	// The last value opens before the send, so that a refused touch changes no host. Where the commit's
	// signature fails after it, main keeps the old key, which each host holds still.
	if err := c.encrypt(ctx); err != nil {
		return nil, err
	}
	// Each host takes the new key beside the old, so that it opens main on either side of the landing.
	for _, s := range r.Stays {
		if err := r.Send(ctx, s, []*age.X25519Identity{fresh, old}); err != nil {
			_, _ = fmt.Fprintf(h.Out, "cannot send %s the new fleet key: %v\n", s, err)
			unreached = append(unreached, s)
		}
	}
	url, err := c.Land(ctx, h.Out, Landing{Topic: "remove-" + r.Server, Title: "chore: remove " + r.Server + ", with a new fleet key",
		Body: body + " Removed by ws macos servers remove " + r.Server + "."})
	if err != nil {
		if url == "" {
			return nil, err
		}
		return unreached, err
	}
	for _, k := range drop {
		if err := h.deleteKey(ctx, repo, k); err != nil {
			return unreached, err
		}
	}
	return unreached, nil
}
