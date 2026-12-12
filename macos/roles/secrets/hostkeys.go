package secrets

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/values"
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

// edited is a clone whose files an edit changed, and whose values fnox encrypted again.
type edited struct {
	clone   *Clone
	repo    Repo
	files   Files
	changed []string
}

// Add makes k's secrets key the recipient of hostname's profile, and lands a change where one is
// due. It runs Confirm before fnox. server is the Mac's name. It needs no admin rights of gh's:
// Deploy registers the deploy key.
func (h HostKeys) Add(ctx context.Context, server, hostname string, k Key) error {
	set := func(f Files) (Files, []string, error) {
		out, changed, err := setHostKey(f, hostname, k.Recipient)
		if err != nil {
			return nil, nil, err
		}
		t, err := taking(f, out, hostname, k)
		if err == nil && t.due() && h.Confirm != nil {
			err = h.Confirm(ctx, t)
		}
		return out, changed, err
	}
	return h.change(ctx, set, func(e edited) error {
		if len(e.changed) == 0 {
			_, _ = fmt.Fprintf(h.Out, "the secrets already hold the secrets key of %s\n", hostname)
			return nil
		}
		_, err := e.clone.Land(ctx, h.Out, Change{Topic: "add-" + hostname, Title: "chore: add the secrets key of " + hostname,
			Body: "Added by ws macos secrets add " + server + ".", Files: e.changed})
		return err
	})
}

// DropHost takes the label hostname out of the recipients in the secrets and lands the change. Then
// it deletes the deploy key titled hostname. It goes by the label, not by the host's secrets key
// now. So a changed key, or a rerun after the change landed, leaves none behind.
func (h HostKeys) DropHost(ctx context.Context, server, hostname string) error {
	return h.change(ctx, func(f Files) (Files, []string, error) { return dropLabel(f, hostname) }, func(e edited) error {
		keys, err := deployKeys(ctx, h.M, GH, e.repo.Slug())
		if err != nil {
			return err
		}
		if err := h.land(ctx, e, server, "secrets key", []string{hostname}); err != nil {
			return err
		}
		for _, k := range keys {
			if k.Title == hostname {
				if err := h.deleteKey(ctx, e.repo, k); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// land lands the change that dropped what of labels, where it changed a file.
func (h HostKeys) land(ctx context.Context, e edited, server, what string, labels []string) error {
	if len(e.changed) == 0 {
		_, _ = fmt.Fprintf(h.Out, "the secrets' recipients hold no %s of %s\n", what, server)
		return nil
	}
	_, err := e.clone.Land(ctx, h.Out, Change{Topic: "remove-" + strings.Join(labels, "-"),
		Title: "chore: remove the " + what + " of " + values.List(labels),
		Body:  "Removed by ws macos servers remove " + server + ".", Files: e.changed})
	return err
}

// change clones the repository, edits its fnox files by edit, writes them and encrypts their values
// again, then runs finish while the clone stays.
func (h HostKeys) change(ctx context.Context, edit func(Files) (Files, []string, error), finish func(edited) error) error {
	clone, err := OpenTree(ctx, h.M, h.Getenv, h.KeyFile)
	if err != nil {
		return err
	}
	defer clone.Close(ctx)
	files, err := readFiles(h.M, clone.Dir)
	if err != nil {
		return err
	}
	files, changed, err := edit(files)
	if err != nil {
		return err
	}
	if err := writeFiles(ctx, h.M, clone.Dir, files, changed); err != nil {
		return err
	}
	if err := reencrypt(ctx, clone, files, changed); err != nil {
		return err
	}
	return finish(edited{clone: clone, repo: clone.Repo, files: files, changed: changed})
}

// deleteKey deletes the deploy key k of the repository and says so.
func (h HostKeys) deleteKey(ctx context.Context, repo Repo, k DeployKey) error {
	if err := deleteDeployKey(ctx, h.M, GH, repo.Slug(), k.ID); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(h.Out, "deleted the deploy key %s of %s\n", k.Title, repo.Slug())
	return nil
}
