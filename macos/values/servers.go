package values

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"syscall"

	"golang.org/x/net/publicsuffix"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshcfg"
)

// NameForm says what a server's name looks like, in the words of each refusal of a bad one.
const NameForm = "a lower-case letter, then up to 11 lower-case letters, digits and -, " +
	"other than direct, first, key and local, and no top-level domain such as dev"

// maxName is the longest a server's name goes: NameForm words it.
const maxName = 12

// IsName reports whether s is a server's name. No top-level domain is, nor are four words. Direct,
// first and key name ssh's direct master socket, ws's first-server file and the key reader's link
// beside the servers'. Local ends a host's mDNS name, which a guests' pattern `*.local` would catch.
func IsName(s string) bool {
	if s == "direct" || s == "first" || s == "key" || s == "local" {
		return false
	}
	if s == "" || len(s) > maxName || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return !isTLD(s)
}

// isTLD reports whether name is a top-level domain of ICANN's, whose real hosts a guests' pattern
// `*.NAME` would catch. It asks for x.NAME, as the list holds a few, such as ck, by `*.ck` alone.
func isTLD(name string) bool {
	_, icann := publicsuffix.PublicSuffix("x." + name)
	return icann
}

// IsHostAlias reports whether s is the Mac's name for a server's host, host.NAME, NAME a server's
// name. ssh's config and known_hosts name the host so, as the server's name alone reaches its guest.
func IsHostAlias(s string) bool {
	name, ok := strings.CutPrefix(s, sshcfg.HostPrefix)
	return ok && IsName(name)
}

// Servers returns the names of the servers in dir, the servers' directory: its directories that
// hold a values.yml, in order. A directory with a file and a bad name is refused.
func Servers(m effect.Machine, dir string) ([]string, error) {
	entries, err := m.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e, ".") {
			continue
		}
		_, err := m.Stat(ServerPath(dir, e))
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !IsName(e) {
			return nil, fmt.Errorf("%s/%s is not a server's name: %s", dir, e, NameForm)
		}
		names = append(names, e)
	}
	return names, nil
}

// Pick returns the name of the server to act on: the one that flag names, or the only one where
// flag is empty. It refuses a flag of a bad form or with no file, and no flag where there are none
// or several.
func Pick(m effect.Machine, dir, flag string) (string, error) {
	if flag != "" && !IsName(flag) {
		return "", fmt.Errorf("--server %s is not a server's name: %s", flag, NameForm)
	}
	names, err := Servers(m, dir)
	if err != nil {
		return "", err
	}
	switch {
	case flag != "":
		for _, n := range names {
			if n == flag {
				return flag, nil
			}
		}
		return "", fmt.Errorf("no server named %s in %s, which holds %s", flag, dir, List(names))
	case len(names) == 0:
		return "", fmt.Errorf("no server in %s: add one by ws macos servers add NAME", dir)
	case len(names) > 1:
		return "", fmt.Errorf("several servers in %s, %s: name one by --server", dir, List(names))
	}
	return names[0], nil
}

// List joins names as prose: srv, hub and srv, hub, lab and srv. No name gives none.
func List(names []string) string {
	switch len(names) {
	case 0:
		return "none"
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
