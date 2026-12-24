// Package loginkeys holds WS_KEYS, the ssh keys that log the maintainer in, which both sides read.
// A machine that sets none follows Default, so that a release changes its keys.
package loginkeys

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/internal/sshkey"
)

// Key is an ssh key that logs in.
type Key struct {
	// Name is the key's name in ws, by sshkey.Check's rule, as it may name a file below ~/.ssh.
	Name string `yaml:"name"`
	// Line is the public key as authorized_keys takes it: TYPE BASE64 and any comment, no options.
	Line string `yaml:"key"`
	// Card marks a key that an OpenPGP card holds. A machine that a person logs in to reads past it.
	Card bool `yaml:"card,omitempty"`
}

// List is WS_KEYS: a key for each device that logs in.
type List []Key

// Default is the list of a machine that sets no WS_KEYS.
func Default() List {
	return List{
		{Name: "yubikey-5c-nano", Card: true,
			Line: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAICH5pNfWuuxyJlL78uxP6bArxz974NMiWW7FRsuSz1d3"},
		{Name: "rex-ipad",
			Line: "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBGdTA5vdYQlDLAISnN+KR6DdPvOmyX1YuzHikYP8xGNtUfDa3eIEVwoKWVkZnIOLY4YixdYVnMC1VUNgwmJuQ0s= rex@iPad"},
	}
}

// UnmarshalYAML decodes a list and refuses one that no machine could take: an empty one, a name
// twice, or a line that is no key alone. It takes yaml's older form, whose unmarshal keeps the
// file's decoder, which refuses an unknown field.
func (l *List) UnmarshalYAML(unmarshal func(any) error) error {
	type plain List // no UnmarshalYAML, so the decode does not come back here
	var p plain
	if err := unmarshal(&p); err != nil {
		return fmt.Errorf("WS_KEYS: %w: give a list of name and key, or leave nothing after the colon for ws's own keys", err)
	}
	if err := List(p).check(); err != nil {
		return err
	}
	*l = List(p)
	return nil
}

// check refuses an empty list, which would lock everyone out, and a key that is not whole. Two names
// that differ in case alone are one, as the Mac's disk takes them for one file.
func (l List) check() error {
	if len(l) == 0 {
		return errors.New("WS_KEYS is an empty list, which would let no one in: leave nothing after the colon for ws's own keys")
	}
	for i, k := range l {
		if err := sshkey.Check(k.Name); err != nil {
			return fmt.Errorf("WS_KEYS, key %d: %w", i+1, err)
		}
		if slices.ContainsFunc(l[:i], func(o Key) bool { return strings.EqualFold(o.Name, k.Name) }) {
			return fmt.Errorf("WS_KEYS names two keys %s: give each a name of its own", k.Name)
		}
		if _, err := check.LoginKey(k.Line); err != nil {
			return fmt.Errorf("WS_KEYS, key %s: its line %w: give TYPE BASE64 and any comment, with no options", k.Name, err)
		}
	}
	return nil
}

// Lines are the keys as the lines of authorized_keys.
func (l List) Lines() []string {
	lines := make([]string, len(l))
	for i, k := range l {
		lines[i] = k.Line
	}
	return lines
}

// AuthorizedKeys is the text of an authorized_keys that holds the list alone. A first boot writes it
// as the unit of root's keys does, so the setup after it leaves the file alone. That setup may still
// set the mode of /root/.ssh, which cloud-init makes 0755 where the image has none.
func (l List) AuthorizedKeys() string { return strings.Join(l.Lines(), "\n") + "\n" }
