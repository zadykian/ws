package secrets

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/values"
)

// DeployKey is a deploy key of a GitHub repository. A host fetches the secrets repository by its
// agent's key, which is a read-only deploy key titled with its hostname.
type DeployKey struct {
	ID       int64
	Title    string
	Key      string
	ReadOnly bool
}

// deployKeyForm is a host agent's deploy key, the .pub's first two fields. A TPM makes no ed25519
// key, so the key is P-256, on a host without one too.
var deployKeyForm = regexp.MustCompile(`^ecdsa-sha2-nistp256 [A-Za-z0-9+/]+={0,2}$`)

// deployKeysJq turns gh's list of deploy keys into a line each, its fields split by tabs, which
// @tsv escapes inside a field.
const deployKeysJq = ".[] | [.id, .title, .key, .read_only] | @tsv"

// tsvField undoes @tsv's escapes.
var tsvField = strings.NewReplacer(`\\`, `\`, `\t`, "\t", `\n`, "\n", `\r`, "\r")

// deployKeys lists the deploy keys of the repository slug by gh, its path gh. A key keeps its
// type and base64 alone, as a recipient does.
func deployKeys(ctx context.Context, m effect.Machine, gh, slug string) ([]DeployKey, error) {
	out, err := m.Run(ctx, gh, "api", "--paginate", "repos/"+slug+"/keys", "--jq", deployKeysJq)
	switch {
	case err != nil && strings.Contains(err.Error(), "HTTP 404"):
		return nil, fmt.Errorf("gh's login reads no deploy keys of %s: they need its admin rights: %w", slug, err)
	case err != nil:
		return nil, fmt.Errorf("cannot list the deploy keys of %s by gh: %w", slug, err)
	}
	var keys []DeployKey
	for line := range strings.Lines(string(out)) {
		if line = strings.TrimSuffix(line, "\n"); line == "" {
			continue
		}
		k, err := deployKeyOf(line)
		if err != nil {
			return nil, fmt.Errorf("gh lists a deploy key of %s that ws cannot read: %w", slug, err)
		}
		keys = append(keys, k)
	}
	return keys, nil
}

// deployKeyOf reads a line of deployKeysJq's.
func deployKeyOf(line string) (DeployKey, error) {
	f := strings.Split(line, "\t")
	if len(f) != 4 {
		return DeployKey{}, fmt.Errorf("%d fields, not 4", len(f))
	}
	id, err := strconv.ParseInt(f[0], 10, 64)
	if err != nil {
		return DeployKey{}, fmt.Errorf("the id %q is no number", f[0])
	}
	readOnly, err := strconv.ParseBool(f[3])
	if err != nil {
		return DeployKey{}, fmt.Errorf("the key %d's read_only %q is no boolean", id, f[3])
	}
	key := strings.Fields(tsvField.Replace(f[2]))
	if len(key) > 2 {
		key = key[:2]
	}
	return DeployKey{ID: id, Title: tsvField.Replace(f[1]), Key: strings.Join(key, " "), ReadOnly: readOnly}, nil
}

// addDeployKey adds key to the repository slug as a read-only deploy key titled title. -f passes
// each field as a string, so that none reads a file by @.
func addDeployKey(ctx context.Context, m effect.Machine, gh, slug, title, key string) error {
	if !deployKeyForm.MatchString(key) {
		return fmt.Errorf("the deploy key %s is not ecdsa-sha2-nistp256 BASE64", title)
	}
	if err := CheckHostname(title); err != nil {
		return err
	}
	if _, err := m.Run(ctx, gh, "api", "-X", "POST", "repos/"+slug+"/keys", "-f", "title="+title,
		"-f", "key="+key, "-F", "read_only=true"); err != nil {
		return fmt.Errorf("cannot add the deploy key %s to %s by gh: %w", title, slug, err)
	}
	return nil
}

func deleteDeployKey(ctx context.Context, m effect.Machine, gh, slug string, id int64) error {
	if _, err := m.Run(ctx, gh, "api", "-X", "DELETE", "repos/"+slug+"/keys/"+strconv.FormatInt(id, 10)); err != nil {
		return fmt.Errorf("cannot delete the deploy key %d of %s by gh: %w", id, slug, err)
	}
	return nil
}

// planDeployKeys says which of keys to delete, and whether to add key under title, so that one
// read-only deploy key titled title holds key. GitHub changes no deploy key in place, and refuses
// a key that the repository holds already. So an older key under title, key under another title
// and key with write access each go before the add.
func planDeployKeys(keys []DeployKey, title, key string) (drop []DeployKey, add bool) {
	add = true
	for _, k := range keys {
		switch {
		case add && k.Title == title && k.Key == key && k.ReadOnly:
			add = false
		case k.Title == title || k.Key == key:
			drop = append(drop, k)
		}
	}
	return drop, add
}

// Deploy makes deployKey the one read-only deploy key titled hostname of the clone c's repository,
// which the host fetches the secrets by. It runs Confirm before it deletes a key that is not the
// host's own under its title. It takes gh's admin rights. byHand lists the secrets' stray keys.
func (h HostKeys) Deploy(ctx context.Context, c *Clone, hostname, deployKey string) (byHand []string, err error) {
	if err := CheckHostname(hostname); err != nil {
		return nil, err
	}
	if !deployKeyForm.MatchString(deployKey) {
		return nil, fmt.Errorf("the deploy key of %s is not ecdsa-sha2-nistp256 BASE64", hostname)
	}
	known, err := knownKeys(h.M, h.Getenv("HOME"))
	if err != nil {
		return nil, err
	}
	keys, err := deployKeys(ctx, h.M, GH, c.Repo.Slug())
	if err != nil {
		return nil, err
	}
	files, err := readFiles(h.M, c.Dir)
	if err != nil {
		return nil, err
	}
	// GitHub changes no deploy key in place, so an older key goes before the new one comes.
	drop, add := planDeployKeys(keys, hostname, deployKey)
	t := Taking{Label: hostname, Key: Key{DeployKey: deployKey}}
	for _, d := range drop {
		if d.Title != hostname || d.Key != deployKey {
			t.DeployKeys = append(t.DeployKeys, d)
		}
	}
	if t.due() && h.Confirm != nil {
		if err := h.Confirm(ctx, t); err != nil {
			return nil, err
		}
	}
	for _, d := range drop {
		if err := h.deleteKey(ctx, c.Repo, d); err != nil {
			return nil, err
		}
	}
	kept := slices.DeleteFunc(keys, func(d DeployKey) bool { return slices.Contains(drop, d) })
	if add {
		if err := addDeployKey(ctx, h.M, GH, c.Repo.Slug(), hostname, deployKey); err != nil {
			return nil, err
		}
		_, _ = fmt.Fprintf(h.Out, "added the read-only deploy key %s to %s\n", hostname, c.Repo.Slug())
		kept = append(kept, DeployKey{Title: hostname, Key: deployKey, ReadOnly: true})
	}
	left, err := strays(files, kept, known)
	if err != nil {
		return nil, err
	}
	for _, s := range left {
		byHand = append(byHand, fmt.Sprintf("By hand: the secrets hold %s under %s, %s: where no server "+
			"holds it now, as after a rebuild, drop it from the secrets' recipients and deploy keys",
			s.Key, values.List(s.Names), s.Why))
	}
	return byHand, nil
}
