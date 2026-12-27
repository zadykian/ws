package kind

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
)

// keysSpec is a unit of the kind keys: the ssh keys that log a user in, as authorized_keys holds
// them. It writes the file whole, so a key that leaves the spec loses its login. A guard's
// login_key goes after it.
type keysSpec struct {
	base
	// User is the account, and Home its home, by a guard's rules for login_key and home.
	User string `toml:"user"`
	Home string `toml:"home"`
	// Keys are the file's lines, each TYPE BASE64 and any comment. An empty list, a key behind an
	// option or one that sshd would pass over fails the load, before a write could lock the user out.
	Keys []string `toml:"keys"`
}

func (s keysSpec) parts(e Env, _ fs.FS) (func(context.Context) ([]resource.Resource, error), error) {
	user, err := loginUser("user", s.User, s.Home)
	if err != nil {
		return nil, err
	}
	if len(s.Keys) == 0 {
		return nil, errors.New("keys is empty, which would let no one in")
	}
	for i, line := range s.Keys {
		if _, err := check.LoginKey(line); err != nil {
			return nil, fmt.Errorf("line %d of keys %w", i+1, err)
		}
	}
	r := userKeys{m: e.M, out: e.Out, sys: e.System, user: user, text: []byte(strings.Join(s.Keys, "\n") + "\n")}
	return func(context.Context) ([]resource.Resource, error) { return []resource.Resource{r}, nil }, nil
}

// userKeys is a user's authorized_keys, whose lines are text's.
type userKeys struct {
	m    effect.Machine
	out  effect.Out
	sys  System
	user account.User
	text []byte
}

// login is a line of authorized_keys as the unit compares it: a key's type and data, and whether an
// option stands before it. A comment is no part of it. A line that holds no key is the zero login.
type login struct {
	key     check.PublicKey
	options bool
}

// logins returns each line of the file once, in its order, as the guard reads it.
func logins(text []byte) []login {
	var all []login
	for _, line := range readKeys(text) {
		var l login
		if line.key != "" {
			typ, data := keyFields(line.key)
			l = login{check.PublicKey{Type: typ, Base64: data}, line.options}
		}
		if !slices.Contains(all, l) {
			all = append(all, l)
		}
	}
	return all
}

// String names the login by its key's fingerprint, as sshd's log does.
func (l login) String() string {
	name := l.key.Fingerprint()
	switch {
	case name == "":
		return "a line that holds no key"
	case l.options:
		return name + " behind its options"
	}
	return name
}

// without returns the logins of all that others lack.
func without(all, others []login) []login {
	return slices.DeleteFunc(slices.Clone(all), func(l login) bool { return slices.Contains(others, l) })
}

// Plan plans one change where a key leaves or joins, or an option goes, so that one headline names
// each key that leaves. The keys' order and comments are no difference. A wrong owner or mode, of
// the file or its directory, is a change too, as sshd passes over a file that others may write.
func (k userKeys) Plan(ctx context.Context) ([]resource.Change, error) {
	if err := checkHome(ctx, k.m, k.sys, k.user); err != nil {
		return nil, err
	}
	owner, err := k.user.Lookup(ctx, k.m)
	if err != nil {
		return nil, err
	}
	before, err := k.user.ReadHome(k.m, authorizedKeys)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	file := path.Join(k.user.Home, authorizedKeys)
	had, want := logins(before), logins(k.text)
	c := writeKeys{out: k.out, file: file, before: before, after: k.text, want: want, leave: without(had, want), join: len(without(want, had))}
	parts := resource.Joined{owner.Dir(k.m, path.Dir(authorizedKeys), 0o700)}
	kept := len(c.leave) == 0 && c.join == 0
	if kept {
		got, err := k.m.RootAttrs(file)
		if err != nil {
			return nil, err
		}
		if got == (effect.Attrs{UID: owner.UID, GID: owner.GID, Mode: 0o600}) {
			return parts.Plan(ctx)
		}
	}
	parts = append(parts, owner.File(k.m, authorizedKeys, k.text, 0o600))
	if c.parts, err = parts.Plan(ctx); err != nil || kept {
		return c.parts, err
	}
	return []resource.Change{c}, nil
}

// writeKeys writes authorized_keys where its keys change. parts are the writes.
type writeKeys struct {
	out           effect.Out
	file          string
	before, after []byte
	want, leave   []login
	join          int
	parts         []resource.Change
}

// String names each key that leaves and counts those that join, then shows the file's diff.
func (c writeKeys) String() string {
	var does []string
	if len(c.leave) > 0 {
		names := make([]string, len(c.leave))
		for i, l := range c.leave {
			names[i] = l.String()
		}
		does = append(does, "remove "+strings.Join(names, ", "))
	}
	if c.join > 0 {
		does = append(does, fmt.Sprintf("add %d key(s)", c.join))
	}
	return fmt.Sprintf("write %s: %s\n%s", c.file, strings.Join(does, "; "), effect.Diff(c.file, c.before, c.after))
}

// Apply writes the file, then has the run's end name each key that left. sshd checks a key at a
// login alone, so a person ends the sessions that it opened.
func (c writeKeys) Apply(ctx context.Context) error {
	for _, part := range c.parts {
		if err := part.Apply(ctx); err != nil {
			return err
		}
	}
	for _, l := range c.leave {
		if l.key.Fingerprint() != "" && !slices.Contains(c.want, login{key: l.key}) {
			c.out.ByHand("%s left %s: end each session that it opened, as those go on", l, c.file)
		}
	}
	return nil
}
