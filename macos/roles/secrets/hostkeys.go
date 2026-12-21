package secrets

import (
	"context"
	"fmt"
	"io"

	"github.com/zadykian/ws/engine/core/effect"
)

// HostKeys changes the host keys that the secrets repository holds, as ws macos secrets add and
// remove do. Each change runs in a temporary clone of the repository and lands by a pull request.
type HostKeys struct {
	M      effect.Machine
	Getenv func(string) string
	// Out takes what the change says, the pull request's link among it.
	Out io.Writer
	// KeyFile is fnox's age key file, whose stub the Nano's PIN and touch open.
	KeyFile string
	// Confirm shows what Add takes where that is due: a secrets key that the label lacks, to compare,
	// or what other labels lose. Its error stops Add, and nothing changes. nil asks nothing.
	Confirm func(context.Context, Taking) error
}

// Add makes k's secrets key the recipient of hostname's profile, and lands a change where one is
// due. It runs Confirm before fnox. server is the Mac's name. It needs no admin rights of gh's:
// Deploy registers the deploy key.
func (h HostKeys) Add(ctx context.Context, server, hostname string, k Key) error {
	c, err := OpenChange(ctx, h.M, h.Getenv, h.KeyFile, "then run add again")
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	before := c.files
	if err := c.SetHostKey(hostname, k.Recipient); err != nil {
		return err
	}
	t, err := taking(before, c.files, hostname, k)
	if err != nil {
		return err
	}
	if t.due() && h.Confirm != nil {
		if err := h.Confirm(ctx, t); err != nil {
			return err
		}
	}
	url, err := c.Land(ctx, h.Out, Landing{Topic: "add-" + hostname, Title: "chore: add the secrets key of " + hostname,
		Body: "Added by ws macos secrets add " + server + "."})
	if err == nil && url == "" {
		_, _ = fmt.Fprintf(h.Out, "the secrets already hold the secrets key of %s\n", hostname)
	}
	return err
}

// DropHost takes the label hostname out of the recipients in the secrets and lands the change. Then
// it deletes the deploy key titled hostname. It goes by the label, not by the host's secrets key
// now. So a changed key, or a rerun after the change landed, leaves none behind.
func (h HostKeys) DropHost(ctx context.Context, server, hostname string) error {
	c, err := OpenChange(ctx, h.M, h.Getenv, h.KeyFile, "")
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	held, err := c.DropLabel(hostname)
	if err != nil {
		return err
	}
	if !held {
		_, _ = fmt.Fprintf(h.Out, "the secrets' recipients hold no secrets key of %s\n", server)
	}
	repo := c.clone.Repo
	keys, err := deployKeys(ctx, h.M, GH, repo.Slug())
	if err != nil {
		return err
	}
	if _, err := c.Land(ctx, h.Out, Landing{Topic: "remove-" + hostname, Title: "chore: remove the secrets key of " + hostname,
		Body: "Removed by ws macos servers remove " + server + "."}); err != nil {
		return err
	}
	for _, k := range keys {
		if k.Title == hostname {
			if err := h.deleteKey(ctx, repo, k); err != nil {
				return err
			}
		}
	}
	return nil
}

// deleteKey deletes the deploy key k of the repository and says so.
func (h HostKeys) deleteKey(ctx context.Context, repo Repo, k DeployKey) error {
	if err := deleteDeployKey(ctx, h.M, GH, repo.Slug(), k.ID); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(h.Out, "deleted the deploy key %s of %s\n", k.Title, repo.Slug())
	return nil
}
