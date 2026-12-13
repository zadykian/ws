package secrets

import (
	"context"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/internal/ghcli"
)

// GuestName is the form of a guest's name, as the host's values take it.
var GuestName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,10}[a-z0-9])?$`)

// signingKeyForm is a guest's sign.pub, its first two fields: P-256 by a TPM, else ed25519.
var signingKeyForm = regexp.MustCompile(`^(ecdsa-sha2-nistp256|ssh-ed25519) [A-Za-z0-9+/]+={0,2}$`)

// scopeHint is how gh's login takes the scopes that the signing keys need.
const scopeHint = "gh auth refresh -s write:ssh_signing_key,admin:ssh_signing_key"

// signingKeys lists the account's signing keys by gh.
func signingKeys(ctx context.Context, m effect.Machine) ([]ghcli.Key, error) {
	keys, err := ghcli.Keys(ctx, m, ghcli.Signing)
	if err != nil {
		return nil, fmt.Errorf("cannot list the account's signing keys by gh: %w: where its login lacks the scope, "+
			"run %s", err, scopeHint)
	}
	return keys, nil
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
		key, title := ghcli.FirstTwo(guests[guest]), guest+"@"+server
		if !signingKeyForm.MatchString(key) {
			return added, fmt.Errorf("the signing key of %s is not ecdsa-sha2-nistp256 or ssh-ed25519 BASE64", title)
		}
		if have[key] {
			continue
		}
		if err := ghcli.AddKey(ctx, m, ghcli.Signing, title, key); err != nil {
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
	var titled []ghcli.Key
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
		if err := ghcli.DeleteKey(ctx, m, ghcli.Signing, k.ID); err != nil {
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
