package secrets

import (
	"context"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/internal/ghcli"
)

// GuestName is the form of a guest's name, as the host's values take it.
var GuestName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,10}[a-z0-9])?$`)

// signingKeyForm is a guest's sign.pub, its first two fields. The host makes each key P-256.
var signingKeyForm = regexp.MustCompile(`^ecdsa-sha2-nistp256 [A-Za-z0-9+/]+={0,2}$`)

// scopeHint is how gh's login takes ws's scopes, those of the signing keys among them.
var scopeHint = ghcli.Refresh

// signingKeys lists the account's signing keys by gh.
func signingKeys(ctx context.Context, m effect.Machine) ([]ghcli.Key, error) {
	keys, err := ghcli.Keys(ctx, m)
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
			return added, fmt.Errorf("the signing key of %s is not ecdsa-sha2-nistp256 BASE64", title)
		}
		if have[key] {
			continue
		}
		if err := ghcli.AddKey(ctx, m, title, key); err != nil {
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

// DropSigningKeys deletes the keys titled GUEST@SERVER, GUEST a guest's name, but those of keep, each
// guest's sign.pub by its name. confirm asks about them first, and a nil one asks nothing. byHand names
// the keys to delete by hand, where confirm refuses, or gh shows no list or no scope to delete them.
func DropSigningKeys(ctx context.Context, m effect.Machine, out io.Writer, server string, keep map[string]string,
	confirm func(old []string) error) (byHand []string, err error) {
	keys, err := signingKeys(ctx, m)
	if err != nil {
		_, _ = fmt.Fprintf(out, "%v\n", err)
		which := "GUEST@" + server
		if len(keep) > 0 {
			which += " but " + strings.Join(keptNames(server, keep), " and ")
		}
		return []string{fmt.Sprintf("By hand: delete each signing key titled %s at %s", which, keysPage)}, nil
	}
	old := titledKeys(keys, server, keep)
	if len(old) == 0 {
		return nil, nil
	}
	var names []string
	for _, k := range old {
		names = append(names, keyName(k))
		byHand = append(byHand, fmt.Sprintf("By hand: delete the signing key %s at %s", keyName(k), keysPage))
	}
	login, err := ghcli.ReadLogin(ctx, m)
	if err != nil {
		_, _ = fmt.Fprintf(out, "%v\n", err)
		return byHand, nil
	}
	if !slices.Contains(login.Scopes, "admin:ssh_signing_key") {
		_, _ = fmt.Fprintf(out, "gh's login lacks admin:ssh_signing_key, which %s gives\n", scopeHint)
		return byHand, nil
	}
	if confirm != nil {
		if err := confirm(names); err != nil {
			_, _ = fmt.Fprintf(out, "%v\n", err)
			return byHand, nil
		}
	}
	for i, k := range old {
		if err := ghcli.DeleteKey(ctx, m, k.ID); err != nil {
			return nil, fmt.Errorf("cannot delete the signing key %s by gh: %w", names[i], err)
		}
		_, _ = fmt.Fprintf(out, "deleted the signing key %s\n", names[i])
	}
	return nil, nil
}

// titledKeys are those of keys titled GUEST@SERVER, GUEST a guest's name, whose bytes keep lacks.
func titledKeys(keys []ghcli.Key, server string, keep map[string]string) []ghcli.Key {
	kept := map[string]bool{}
	for _, pub := range keep {
		kept[ghcli.FirstTwo(pub)] = true
	}
	return slices.DeleteFunc(keys, func(k ghcli.Key) bool {
		guest, ok := strings.CutSuffix(k.Title, "@"+server)
		return !ok || !GuestName.MatchString(guest) || kept[k.Key]
	})
}

// keptNames names each key of keep, sorted by its guest.
func keptNames(server string, keep map[string]string) []string {
	var names []string
	for _, guest := range slices.Sorted(maps.Keys(keep)) {
		names = append(names, keyName(ghcli.Key{Title: guest + "@" + server, Key: ghcli.FirstTwo(keep[guest])}))
	}
	return names
}

// keyName is k's title and the fingerprint that GitHub's page shows, as a guest's old key and its
// present one share the title.
func keyName(k ghcli.Key) string {
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k.Key))
	if err != nil {
		return k.Title
	}
	return k.Title + " " + ssh.FingerprintSHA256(pub)
}
