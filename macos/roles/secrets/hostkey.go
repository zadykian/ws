package secrets

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/zadykian/ws/internal/agekey"
)

// hostKeyForm is a guest's ed25519 host key as a recipient of old: the .pub's first two fields. It
// stays in the tables until the guest's drop, as a guest holds no secret now.
var hostKeyForm = regexp.MustCompile(`^ssh-ed25519 [A-Za-z0-9+/]+={0,2}$`)

// errNotSetUp stops a change to a repository that init has not set up.
var errNotSetUp = errors.New("the secrets repository is not set up: run ws macos secrets init")

// setHostKey makes key, a host's secrets key, the recipient of hostname's label in fnox.toml and in its
// profile. The profile is made where missing, with fnox.toml's Nano and backup. It takes key from any
// other label first, as for a new hostname. changed lists the files it changed, fnox.toml first, then by name.
func setHostKey(f Files, hostname, key string) (out Files, changed []string, err error) {
	if err := CheckHostname(hostname); err != nil {
		return nil, nil, err
	}
	if !agekey.Recipient.MatchString(key) {
		return nil, nil, errors.New("the secrets key is not of the form age1 and 58 characters of bech32")
	}
	text, ok := f[SharedFile]
	if !ok {
		return nil, nil, errNotSetUp
	}
	shared, err := Recipients(text, SharedProvider)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", SharedFile, err)
	}
	if shared[NanoLabel] == "" || shared[BackupLabel] == "" {
		return nil, nil, errNotSetUp
	}
	if key == shared[NanoLabel] || key == shared[BackupLabel] {
		return nil, nil, errors.New("the secrets key is the Nano's or the backup's recipient, which no host holds")
	}
	set := func(r map[string]string) {
		dropRecipient(r, key)
		r[hostname] = key
	}
	e := edit{out: maps.Clone(f)}
	if err := e.apply(SharedFile, SharedProvider, set); err != nil {
		return nil, nil, err
	}
	own := ProfileFile(hostname)
	for _, name := range profileFiles(f) {
		change := func(r map[string]string) { dropRecipient(r, key) }
		if name == own {
			change = set
		}
		if err := e.apply(name, ProfileProvider, change); err != nil {
			return nil, nil, err
		}
	}
	if _, ok := f[own]; !ok {
		text, err := WithRecipients(fmt.Appendf(nil, profileStart, hostname, ProfileProvider), ProfileProvider,
			map[string]string{NanoLabel: shared[NanoLabel], BackupLabel: shared[BackupLabel], hostname: key})
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", own, err)
		}
		e.out[own] = text
		e.changed = append(e.changed, own)
	}
	return e.out, sharedFirst(e.changed), nil
}

// dropKey takes key, a secrets key or a guest's host key, from every table of recipients. A secrets key's
// profile stays with its values, so that a rebuilt host takes it again, and a guest's goes, as no
// guest holds a secret now. changed lists the files it changed or removed, as setHostKey's does,
// and labels the labels that held key: none where none did.
func dropKey(f Files, key string) (out Files, changed, labels []string, err error) {
	if !hostKeyForm.MatchString(key) && !agekey.Recipient.MatchString(key) {
		return nil, nil, nil, errors.New("the key is neither a secrets key, age1..., nor ssh-ed25519 BASE64")
	}
	held := map[string]bool{}
	drop := func(r map[string]string) {
		for label, recipient := range r {
			if recipient == key {
				held[label] = true
			}
		}
		dropRecipient(r, key)
	}
	out, changed, err = applyEverywhere(f, drop)
	if err != nil {
		return nil, nil, nil, err
	}
	if held[NanoLabel] || held[BackupLabel] {
		return nil, nil, nil, errors.New("the key is the Nano's or the backup's recipient, which no server holds")
	}
	if hostKeyForm.MatchString(key) {
		// A guest's profile is the one whose own label held its key.
		for _, name := range profileFiles(f) {
			r, err := Recipients(f[name], ProfileProvider)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("%s: %w", name, err)
			}
			if r[profileFileName.FindStringSubmatch(name)[1]] == key {
				delete(out, name)
				changed = append(changed, name)
			}
		}
		changed = slices.Compact(sharedFirst(changed))
	}
	return out, changed, slices.Sorted(maps.Keys(held)), nil
}

// dropLabel takes the label hostname from every table of recipients, whatever key it holds, so that
// a secrets key that the host changed since add is out too. A file stays with its values. changed lists
// the files it changed, as dropKey's does.
func dropLabel(f Files, hostname string) (out Files, changed []string, err error) {
	if err := CheckHostname(hostname); err != nil {
		return nil, nil, err
	}
	return applyEverywhere(f, func(r map[string]string) { delete(r, hostname) })
}

// applyEverywhere runs change on the recipients of fnox.toml and of each profile file.
func applyEverywhere(f Files, change func(map[string]string)) (Files, []string, error) {
	e := edit{out: maps.Clone(f)}
	if _, ok := f[SharedFile]; ok {
		if err := e.apply(SharedFile, SharedProvider, change); err != nil {
			return nil, nil, err
		}
	}
	for _, name := range profileFiles(f) {
		if err := e.apply(name, ProfileProvider, change); err != nil {
			return nil, nil, err
		}
	}
	return e.out, sharedFirst(e.changed), nil
}

// profileStart is a new profile file, whose recipients WithRecipients sets.
const profileStart = `# The values of the server %[1]s alone, which fnox -P %[1]s set NAME --provider %[2]s adds.
[providers.%[2]s]
type = "age"

[providers.%[2]s.recipients]

[secrets]
`

// dropRecipient takes key from every label of r that holds it.
func dropRecipient(r map[string]string, key string) {
	maps.DeleteFunc(r, func(_, recipient string) bool { return recipient == key })
}

// profileFiles are the names of f's profile files, sorted.
func profileFiles(f Files) []string {
	var names []string
	for name := range f {
		if isProfileFile(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// sharedFirst sorts names by name, with SharedFile first.
func sharedFirst(names []string) []string {
	slices.SortFunc(names, func(a, b string) int {
		switch {
		case a == b:
			return 0
		case a == SharedFile:
			return -1
		case b == SharedFile:
			return 1
		case a < b:
			return -1
		}
		return 1
	})
	return names
}

// edit rewrites the recipients of a repository's files, and keeps the names of those it changed.
type edit struct {
	out     Files
	changed []string
}

// apply changes the recipients of provider in the file name. It rewrites the file only where the
// recipients differ, as fnox's reencrypt rewrites every value of a file it runs on.
func (e *edit) apply(name, provider string, change func(map[string]string)) error {
	before, err := Recipients(e.out[name], provider)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	after := maps.Clone(before)
	change(after)
	if maps.Equal(before, after) {
		return nil
	}
	text, err := WithRecipients(e.out[name], provider, after)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	e.out[name] = text
	e.changed = append(e.changed, name)
	return nil
}
