package secrets

import (
	"context"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// SigningKey is an ssh signing key of the maintainer's account on GitHub. A guest's is titled
// GUEST@SERVER, so that the removal of SERVER finds its guests' keys.
type SigningKey struct {
	ID         int64
	Title, Key string
}

// GuestName is the form of a guest's name, as the host's values take it.
var GuestName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,10}[a-z0-9])?$`)

// signingKeyForm is a guest's sign.pub, its first two fields: P-256 by a TPM, else ed25519.
var signingKeyForm = regexp.MustCompile(`^(ecdsa-sha2-nistp256|ssh-ed25519) [A-Za-z0-9+/]+={0,2}$`)

// signingKeysJq turns gh's list of signing keys into a line each, its fields split by tabs.
const signingKeysJq = ".[] | [.id, .title, .key] | @tsv"

// scopeHint is how gh's login takes the scopes that the signing keys need.
const scopeHint = "gh auth refresh -s write:ssh_signing_key,admin:ssh_signing_key"

// signingKeys lists the account's signing keys by gh. A key keeps its type and base64 alone.
func signingKeys(ctx context.Context, m effect.Machine) ([]SigningKey, error) {
	out, err := m.Run(ctx, GH, "api", "--paginate", "user/ssh_signing_keys", "--jq", signingKeysJq)
	if err != nil {
		return nil, fmt.Errorf("cannot list the account's signing keys by gh: %w: where its login lacks the scope, "+
			"run %s", err, scopeHint)
	}
	var keys []SigningKey
	for line := range strings.Lines(string(out)) {
		if line = strings.TrimSuffix(line, "\n"); line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			return nil, fmt.Errorf("gh lists a signing key of %d fields, not 3", len(f))
		}
		id, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("gh lists a signing key whose id %q is no number", f[0])
		}
		keys = append(keys, SigningKey{ID: id, Title: tsvField.Replace(f[1]), Key: firstTwo(tsvField.Replace(f[2]))})
	}
	return keys, nil
}

// firstTwo keeps a public key's type and base64, as a comment differs from file to file.
func firstTwo(key string) string {
	f := strings.Fields(key)
	if len(f) > 2 {
		f = f[:2]
	}
	return strings.Join(f, " ")
}

// AddSigningKeys adds each guest's key of guests, its sign.pub by its name, that the account lacks,
// titled GUEST@SERVER. It returns the titles that it added, so a second run adds none. A key that
// the account holds under another title stays unchanged, as GitHub takes a key once.
func AddSigningKeys(ctx context.Context, m effect.Machine, server string, guests map[string]string) ([]string, error) {
	if len(guests) == 0 {
		return nil, nil
	}
	held, err := signingKeys(ctx, m)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, k := range held {
		have[k.Key] = true
	}
	var added []string
	for _, guest := range slices.Sorted(maps.Keys(guests)) {
		key, title := firstTwo(guests[guest]), guest+"@"+server
		if !signingKeyForm.MatchString(key) {
			return added, fmt.Errorf("the signing key of %s is not ecdsa-sha2-nistp256 or ssh-ed25519 BASE64", title)
		}
		if have[key] {
			continue
		}
		if _, err := m.Run(ctx, GH, "api", "-X", "POST", "user/ssh_signing_keys", "-f", "title="+title,
			"-f", "key="+key); err != nil {
			return added, fmt.Errorf("cannot add the signing key %s by gh: %w: where its login lacks the scope, run %s",
				title, err, scopeHint)
		}
		have[key] = true
		added = append(added, title)
	}
	return added, nil
}

// keysPage is where a person deletes a signing key by hand.
const keysPage = "https://github.com/settings/keys"

// DropSigningKeys deletes the keys titled GUEST@SERVER, GUEST a guest's name, so one titled by hand
// stays. Without the scope admin:ssh_signing_key, or where gh lists none, byHand names each to
// delete, as the removal goes on all the same.
func DropSigningKeys(ctx context.Context, m effect.Machine, out io.Writer, server string) (byHand []string, err error) {
	keys, err := signingKeys(ctx, m)
	if err != nil {
		_, _ = fmt.Fprintf(out, "%v\n", err)
		return []string{fmt.Sprintf("By hand: delete each signing key titled GUEST@%s at %s", server, keysPage)}, nil
	}
	var titled []SigningKey
	for _, k := range keys {
		if guest, ok := strings.CutSuffix(k.Title, "@"+server); ok && GuestName.MatchString(guest) {
			titled = append(titled, k)
		}
	}
	if len(titled) == 0 {
		return nil, nil
	}
	if admin, err := hasScope(ctx, m, "admin:ssh_signing_key"); err != nil || !admin {
		_, _ = fmt.Fprintf(out, "gh's login lacks admin:ssh_signing_key, which %s gives\n", scopeHint)
		for _, k := range titled {
			byHand = append(byHand, fmt.Sprintf("By hand: delete the signing key %s at %s", k.Title, keysPage))
		}
		return byHand, nil
	}
	for _, k := range titled {
		if _, err := m.Run(ctx, GH, "api", "-X", "DELETE", "user/ssh_signing_keys/"+strconv.FormatInt(k.ID, 10)); err != nil {
			return nil, fmt.Errorf("cannot delete the signing key %s by gh: %w", k.Title, err)
		}
		_, _ = fmt.Fprintf(out, "deleted the signing key %s\n", k.Title)
	}
	return nil, nil
}

// hasScope says whether gh's login holds the OAuth scope, as GitHub's header X-Oauth-Scopes lists
// them. A token of another kind sends no such header, and holds none.
func hasScope(ctx context.Context, m effect.Machine, scope string) (bool, error) {
	text, err := m.Run(ctx, GH, "api", "--include", "user")
	if err != nil {
		return false, err
	}
	for line := range strings.Lines(string(text)) {
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(name, "X-Oauth-Scopes") {
			for s := range strings.SplitSeq(value, ",") {
				if strings.TrimSpace(s) == scope {
					return true, nil
				}
			}
		}
	}
	return false, nil
}
