package secrets

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// hostKeyForm is a guest's ed25519 host key as a recipient of old: the .pub's first two fields.
var hostKeyForm = regexp.MustCompile(`^ssh-ed25519 [A-Za-z0-9+/]+={0,2}$`)

// errNotSetUp stops a change to a repository that init has not set up.
var errNotSetUp = errors.New("the secrets repository is not set up: run ws macos secrets init")

// dropLabel takes the label hostname from every table of recipients, whatever key it holds, so that
// a secrets key that the host changed since is out too. A file stays with its values. changed lists
// the files it changed.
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
