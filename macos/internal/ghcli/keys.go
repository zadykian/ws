// Package ghcli runs gh on the Mac, as the user, for what ws asks of the account on GitHub: its
// ssh keys of either kind. gh holds the login, so no token passes through ws.
package ghcli

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

// GH is gh where state/gh copies it, and where git's credential command runs it.
const GH = "/usr/local/bin/gh"

// answerWait bounds a call of gh to GitHub. Its answer comes in a second or two, and a network
// that drops the call would hold a run past any person's wait.
const answerWait = 30 * time.Second

// run runs gh with args under answerWait, and names the wait where it ends the call.
func run(ctx context.Context, m effect.Machine, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()
	out, err := m.Run(ctx, GH, args...)
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("GitHub gave gh no answer in %s", answerWait)
	}
	return out, err
}

// Kind is a kind of the account's ssh keys: its path in GitHub's API, and its name in a line.
type Kind struct{ path, Name string }

// The account's two kinds of ssh keys. GitHub keeps them apart: a key of one kind is not one of
// the other.
var (
	Auth    = Kind{"user/keys", "authentication key"}
	Signing = Kind{"user/ssh_signing_keys", "signing key"}
)

// Key is an ssh key of the account on GitHub. Key holds its type and base64 alone.
type Key struct {
	ID         int64
	Title, Key string
}

// keysJq turns gh's list of keys into a line each, its fields split by tabs.
const keysJq = ".[] | [.id, .title, .key] | @tsv"

// tsvField undoes @tsv's escapes.
var tsvField = strings.NewReplacer(`\\`, `\`, `\t`, "\t", `\n`, "\n", `\r`, "\r")

// Keys lists the account's keys of kind k.
func Keys(ctx context.Context, m effect.Machine, k Kind) ([]Key, error) {
	out, err := run(ctx, m, "api", "--paginate", k.path, "--jq", keysJq)
	if err != nil {
		return nil, err
	}
	var keys []Key
	for line := range strings.Lines(string(out)) {
		if line = strings.TrimSuffix(line, "\n"); line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			return nil, fmt.Errorf("gh lists a %s of %d fields, not 3", k.Name, len(f))
		}
		id, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("gh lists a %s whose id %q is no number", k.Name, f[0])
		}
		keys = append(keys, Key{ID: id, Title: tsvField.Replace(f[1]), Key: FirstTwo(tsvField.Replace(f[2]))})
	}
	return keys, nil
}

// AddKey adds key to the account as a key of kind k, titled title.
func AddKey(ctx context.Context, m effect.Machine, k Kind, title, key string) error {
	_, err := run(ctx, m, "api", "-X", "POST", k.path, "-f", "title="+title, "-f", "key="+key)
	return err
}

// DeleteKey deletes the account's key of kind k whose id is id.
func DeleteKey(ctx context.Context, m effect.Machine, k Kind, id int64) error {
	_, err := run(ctx, m, "api", "-X", "DELETE", k.path+"/"+strconv.FormatInt(id, 10))
	return err
}

// FirstTwo keeps a public key's type and base64, as a comment differs from file to file.
func FirstTwo(key string) string {
	f := strings.Fields(key)
	if len(f) > 2 {
		f = f[:2]
	}
	return strings.Join(f, " ")
}
