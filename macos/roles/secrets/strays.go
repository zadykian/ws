package secrets

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/internal/agekey"
)

// stray is a key of the secrets that ties to no host, under Names, the labels and deploy keys'
// titles, sorted. Why says what it lacks. A server's line gone from known_hosts, or a new hostname,
// leaves its older keys so.
type stray struct {
	Key   string
	Names []string
	Why   string
}

// The reasons of a stray.
const (
	unknownKey   = "a key of no host in known_hosts"
	unpairedKeep = "a secrets key whose label titles no deploy key"
)

// strays are the keys of no pair in f's recipients and keys, sorted by their first name. An ed25519
// key pairs with known, a profile's secrets key with a deploy key under its label. A deploy key
// needs no profile, as a host may have none. The Nano's, the backup's and the fleet's recipients
// are none.
func strays(f Files, keys []DeployKey, known map[string]bool) ([]stray, error) {
	names, why := map[string][]string{}, map[string]string{}
	note := func(key, name, reason string) {
		if !slices.Contains(names[key], name) {
			names[key], why[key] = append(names[key], name), reason
		}
	}
	titles := map[string]bool{}
	for _, k := range keys {
		titles[k.Title] = true
	}
	for _, file := range append([]string{SharedFile}, profileFiles(f)...) {
		text, ok := f[file]
		if !ok {
			continue
		}
		provider := ProfileProvider
		if file == SharedFile {
			provider = SharedProvider
		}
		r, err := Recipients(text, provider)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for label, key := range r {
			switch {
			case hostKeyForm.MatchString(key) && !known[key]:
				note(key, label, unknownKey)
			case label != NanoLabel && label != BackupLabel && label != FleetLabel && agekey.Recipient.MatchString(key) &&
				!titles[label]:
				note(key, label, unpairedKeep)
			}
		}
	}
	for _, k := range keys {
		if hostKeyForm.MatchString(k.Key) && !known[k.Key] {
			note(k.Key, k.Title, unknownKey)
		}
	}
	strays := make([]stray, 0, len(names))
	for key, n := range names {
		slices.Sort(n)
		strays = append(strays, stray{Key: key, Names: n, Why: why[key]})
	}
	slices.SortFunc(strays, func(a, b stray) int {
		return cmp.Or(strings.Compare(a.Names[0], b.Names[0]), strings.Compare(a.Key, b.Key))
	})
	return strays, nil
}
