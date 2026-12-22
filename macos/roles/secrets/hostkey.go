package secrets

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/zadykian/ws/internal/agekey"
)

// hostKeyForm is a guest's ed25519 host key as a recipient of old: the .pub's first two fields.
// Add lists one that known_hosts lacks.
var hostKeyForm = regexp.MustCompile(`^ssh-ed25519 [A-Za-z0-9+/]+={0,2}$`)

// errNotSetUp stops a change to a repository that init has not set up.
var errNotSetUp = errors.New("the secrets repository is not set up: run ws macos secrets init")

// setHostKey makes key, a host's secrets key, the recipient of hostname's label in its profile
// alone: the host opens fnox.toml's shared values by the fleet key. The profile is made where
// missing, with fnox.toml's Nano and backup. It takes key from any other profile's label first, as
// for a new hostname. changed lists the profiles it changed, by name.
func setHostKey(f Files, hostname, key string) (out Files, changed []string, err error) {
	if err := CheckHostname(hostname); err != nil {
		return nil, nil, err
	}
	if !agekey.Recipient.MatchString(key) {
		return nil, nil, errors.New("the secrets key is not of the form age1 and 58 characters of bech32")
	}
	shared, err := f.shared()
	if err != nil {
		return nil, nil, err
	}
	if key == shared[NanoLabel] || key == shared[BackupLabel] || key == shared[FleetLabel] {
		return nil, nil, errors.New("the secrets key is the Nano's, the backup's or the fleet's recipient, which no host holds alone")
	}
	set := func(r map[string]string) {
		dropRecipient(r, key)
		r[hostname] = key
	}
	e := edit{out: maps.Clone(f)}
	own := ProfileFile(hostname)
	for _, name := range profileFiles(f) {
		change := func(r map[string]string) { dropRecipient(r, key) }
		if name == own {
			change = set
		}
		if err := e.apply(name, change); err != nil {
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

// dropLabel takes the label hostname from every table of recipients, whatever key it holds, so that
// a secrets key that the host changed since add is out too. A file stays with its values. changed
// lists the files it changed, as setHostKey's does.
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
		if err := e.apply(SharedFile, change); err != nil {
			return nil, nil, err
		}
	}
	for _, name := range profileFiles(f) {
		if err := e.apply(name, change); err != nil {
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

// apply changes the recipients of the file name. It rewrites the file only where they differ, as
// fnox's reencrypt rewrites every value of a file it runs on.
func (e *edit) apply(name string, change func(map[string]string)) error {
	conf, _, err := e.out.Config(name)
	if err != nil {
		return err
	}
	after := maps.Clone(conf.Recipients)
	change(after)
	if maps.Equal(conf.Recipients, after) {
		return nil
	}
	text, err := WithRecipients(e.out[name], providerOf(name), after)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	e.out[name] = text
	e.changed = append(e.changed, name)
	return nil
}

// with is names and more, each once, sorted by sharedFirst.
func with(names []string, more ...string) []string {
	return sharedFirst(slices.Compact(slices.Sorted(slices.Values(slices.Concat(names, more)))))
}
