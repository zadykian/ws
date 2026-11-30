package secrets

import (
	"context"
	"fmt"
	"io"
	"slices"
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
	// Confirm shows what Add takes where that is due: a keeper that the label lacks, to compare, or
	// what other labels lose. Its error stops Add, and nothing changes. nil asks nothing.
	Confirm func(context.Context, Taking) error
}

// edited is a clone whose files an edit changed, and whose values fnox encrypted again.
type edited struct {
	clone   *Clone
	repo    Repo
	keys    []DeployKey
	files   Files
	changed []string
}

// Add makes k's keeper hostname's recipient and its deploy key the read-only one titled hostname,
// and lands a change where one is due. It lists the deploy keys before the Nano's touch, and runs
// Confirm before fnox and before any deploy key changes. server is the Mac's name. byHand lists
// the secrets' stray keys.
func (h HostKeys) Add(ctx context.Context, server, hostname string, k Keeper) (byHand []string, err error) {
	known, err := knownKeys(h.M, h.Getenv("HOME"))
	if err != nil {
		return nil, err
	}
	set := func(f Files, keys []DeployKey) (Files, []string, error) {
		out, changed, err := setHostKey(f, hostname, k.Recipient)
		if err != nil {
			return nil, nil, err
		}
		t, err := taking(f, out, hostname, k, keys)
		if err == nil && t.due() && h.Confirm != nil {
			err = h.Confirm(ctx, t)
		}
		return out, changed, err
	}
	err = h.change(ctx, set, func(e edited) error {
		// GitHub changes no deploy key in place, so an older key goes before the new one comes.
		drop, add := planDeployKeys(e.keys, hostname, k.DeployKey)
		for _, d := range drop {
			if err := h.deleteKey(ctx, e.repo, d); err != nil {
				return err
			}
		}
		if add {
			if err := addDeployKey(ctx, h.M, GH, e.repo.Slug(), hostname, k.DeployKey); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(h.Out, "added the read-only deploy key %s to %s\n", hostname, e.repo.Slug())
		}
		kept := slices.DeleteFunc(e.keys, func(d DeployKey) bool { return slices.Contains(drop, d) })
		if add {
			kept = append(kept, DeployKey{Title: hostname, Key: k.DeployKey, ReadOnly: true})
		}
		left, err := strays(e.files, kept, known)
		if err != nil {
			return err
		}
		for _, s := range left {
			byHand = append(byHand, fmt.Sprintf("By hand: the secrets hold %s under %s, %s: where no server "+
				"holds it now, as after a rebuild, drop it from the secrets' recipients and deploy keys",
				s.Key, values.List(s.Names), s.Why))
		}
		if len(e.changed) == 0 {
			_, _ = fmt.Fprintf(h.Out, "the secrets already hold the keeper of %s\n", hostname)
			return nil
		}
		_, err = e.clone.Land(ctx, h.Out, Change{Topic: "add-" + hostname, Title: "chore: add the keeper of " + hostname,
			Body: "Added by ws macos secrets add " + server + ".", Files: e.changed})
		return err
	})
	if err != nil {
		return nil, err
	}
	return byHand, nil
}

// Drop takes key, a guest's ssh host key of old, out of the recipients in the secrets, removes the
// guest's profile and lands the change. Then it deletes each deploy key that holds key, whatever its
// title, as a server whose hostname changed may hold it under another.
func (h HostKeys) Drop(ctx context.Context, server, key string) error {
	var labels []string
	drop := func(f Files, _ []DeployKey) (out Files, changed []string, err error) {
		out, changed, labels, err = dropKey(f, key)
		return out, changed, err
	}
	return h.change(ctx, drop, func(e edited) error {
		if err := h.land(ctx, e, server, "host key", labels); err != nil {
			return err
		}
		return h.deleteKeys(ctx, e, func(k DeployKey) bool { return k.Key == key })
	})
}

// DropHost takes the label hostname out of the recipients in the secrets and lands the change. Then
// it deletes the deploy key titled hostname. It goes by the label, not by the keeper that the host
// holds now, so that a keeper that changed, or a rerun after the change landed, leaves none behind.
func (h HostKeys) DropHost(ctx context.Context, server, hostname string) error {
	drop := func(f Files, _ []DeployKey) (Files, []string, error) { return dropLabel(f, hostname) }
	return h.change(ctx, drop, func(e edited) error {
		if err := h.land(ctx, e, server, "keeper", []string{hostname}); err != nil {
			return err
		}
		return h.deleteKeys(ctx, e, func(k DeployKey) bool { return k.Title == hostname })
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
		Body:  "Removed by ws macos remove " + server + ".", Files: e.changed})
	return err
}

// deleteKeys deletes each of e's deploy keys that match says.
func (h HostKeys) deleteKeys(ctx context.Context, e edited, match func(DeployKey) bool) error {
	for _, k := range e.keys {
		if match(k) {
			if err := h.deleteKey(ctx, e.repo, k); err != nil {
				return err
			}
		}
	}
	return nil
}

// change clones the repository, edits its fnox files by edit, which the deploy keys inform, writes
// them and encrypts their values again, then runs finish while the clone stays.
func (h HostKeys) change(ctx context.Context, edit func(Files, []DeployKey) (Files, []string, error),
	finish func(edited) error) error {
	repo, err := RepoOf(h.M, Tree)
	if err != nil {
		return err
	}
	clone, err := Open(ctx, h.M, repo)
	if err != nil {
		return err
	}
	defer clone.Close(ctx)
	clone.FnoxEnv = fnoxEnv(h.Getenv, h.KeyFile)
	keys, err := deployKeys(ctx, h.M, GH, repo.Slug())
	if err != nil {
		return err
	}
	files, err := readFiles(h.M, clone.Dir)
	if err != nil {
		return err
	}
	files, changed, err := edit(files, keys)
	if err != nil {
		return err
	}
	if err := writeFiles(ctx, h.M, clone.Dir, files, changed); err != nil {
		return err
	}
	if err := reencrypt(ctx, clone, files, changed); err != nil {
		return err
	}
	return finish(edited{clone: clone, repo: repo, keys: keys, files: files, changed: changed})
}

// deleteKey deletes the deploy key k of the repository and says so.
func (h HostKeys) deleteKey(ctx context.Context, repo Repo, k DeployKey) error {
	if err := deleteDeployKey(ctx, h.M, GH, repo.Slug(), k.ID); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(h.Out, "deleted the deploy key %s of %s\n", k.Title, repo.Slug())
	return nil
}
