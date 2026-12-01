// Package aptcache is the aptcache role: apt-cacher-ng on a host, which serves Ubuntu's archive to
// the host's apt and its guests'.
package aptcache

import (
	"errors"
	"io/fs"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

const (
	// SourcesFile is apt's deb822 file of Ubuntu's archive.
	SourcesFile = "/etc/apt/sources.list.d/ubuntu.sources"
	mirrorFile  = "mirror+file:"
)

// Mirrors returns the cache's backends, each ending in a slash. They are the http mirrors of
// SourcesFile, those of its mirror+file: sources, then Ubuntu's own for arch, Go's name of it. No
// https mirror is among them, as apt asks no probe for one. The list is never empty: acng fails on
// an empty one.
func Mirrors(m effect.Machine, arch string) ([]string, error) {
	var urls []string
	data, err := m.ReadFile(SourcesFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, w := range uriWords(string(data)) {
		list, ok := strings.CutPrefix(w, mirrorFile)
		if !ok {
			urls = append(urls, w)
			continue
		}
		body, err := m.ReadFile(strings.TrimPrefix(list, "//"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, line := range strings.Split(string(body), "\n") {
			if f := strings.Fields(line); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
				urls = append(urls, f[0])
			}
		}
	}
	if arch == "arm64" {
		urls = append(urls, "http://ports.ubuntu.com/ubuntu-ports/")
	} else {
		urls = append(urls, "http://archive.ubuntu.com/ubuntu/", "http://security.ubuntu.com/ubuntu/")
	}
	var out []string
	seen := map[string]bool{}
	for _, u := range urls {
		if !strings.HasPrefix(u, "http://") {
			continue
		}
		if !strings.HasSuffix(u, "/") {
			u += "/"
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	return out, nil
}

// uriWords returns the words of the URIs field of each enabled stanza of a deb822 file that holds
// binary packages, with the field's continuation lines, in their order. A blank line ends a stanza.
func uriWords(deb822 string) []string {
	var words []string
	var uris []string
	enabled, binary := true, true
	field := ""
	flush := func() {
		if enabled && binary {
			words = append(words, uris...)
		}
		uris, enabled, binary, field = nil, true, true, ""
	}
	for _, line := range strings.Split(deb822, "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 0:
			flush()
		case line[0] == ' ' || line[0] == '\t':
			if field == "uris" {
				uris = append(uris, f...)
			}
		case line[0] == '#':
		default:
			name, val, _ := strings.Cut(line, ":")
			field = strings.ToLower(strings.TrimSpace(name))
			v := strings.Fields(val)
			switch field {
			case "uris":
				uris = append(uris, v...)
			case "enabled":
				enabled = len(v) == 0 || !strings.EqualFold(v[0], "no")
			case "types":
				binary = slices.ContainsFunc(v, func(t string) bool { return strings.EqualFold(t, "deb") })
			}
		}
	}
	flush()
	return words
}
