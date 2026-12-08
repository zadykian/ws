package daemon

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/ubuntu/values"
)

// DefaultUsername is a server's username where its table names none, as such servers take any.
const DefaultUsername = "token"

// Server is one of git's servers besides GitHub, a table of WS_GIT_TOKENS, which a guest's call to
// /KEY/ on the git proxy's loopback leads to.
type Server struct {
	// Key is values.GitServerKey of the URL.
	Key      string
	URL      *url.URL
	Username string
	Token    string
}

// table is one table of WS_GIT_TOKENS, its key the server's URL. The git proxy sends the token on
// each call, so proactive_auth asks nothing more of it.
type table struct {
	Token         string `toml:"token"`
	Username      string `toml:"username"`
	ProactiveAuth bool   `toml:"proactive_auth"`
}

// word is a token or a username: one word of printable characters.
var word = regexp.MustCompile(`^[^\s\p{Z}\v\p{C}]+$`)

// ParseServers reads the TOML of WS_GIT_TOKENS, sorted by key. It refuses a key that ws does not
// know and a URL that is no https:// base. So it does two URLs of one key, or a key of GitHub's
// paths, and a token or username of more than one word. No error holds a value or a URL.
func ParseServers(text []byte) ([]Server, error) {
	var tables map[string]table
	d := toml.NewDecoder(bytes.NewReader(text))
	d.DisallowUnknownFields()
	if err := d.Decode(&tables); err != nil {
		return nil, scrub(err)
	}
	var all []Server
	for i, raw := range slices.Sorted(maps.Keys(tables)) {
		t := tables[raw]
		u, err := url.Parse(raw)
		at := fmt.Sprintf("the table %d of %d, by URL", i+1, len(tables))
		switch {
		case err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.RawQuery != "" ||
			u.Fragment != "" || !hostName.MatchString(u.Hostname()):
			return nil, fmt.Errorf("%s: its URL is no https:// URL of a server's name, with no user, query or fragment", at)
		case !word.MatchString(t.Token):
			return nil, fmt.Errorf("%s: its token is not one word", at)
		case t.Username != "" && !word.MatchString(t.Username):
			return nil, fmt.Errorf("%s: its username is not one word", at)
		}
		if t.Username == "" {
			t.Username = DefaultUsername
		}
		// The key is the trimmed URL's, as git's route is: https://github.com/ is GitHub's own.
		u.Path = strings.TrimSuffix(u.Path, "/")
		u.RawPath = ""
		all = append(all, Server{Key: values.GitServerKey(u.String()), URL: u, Username: t.Username, Token: t.Token})
	}
	slices.SortFunc(all, func(a, b Server) int { return strings.Compare(a.Key, b.Key) })
	for i, s := range all {
		if slices.Contains(githubPaths, s.Key) {
			return nil, errors.New("a table's URL gives a key that leads to GitHub: GitHub takes the App's token alone")
		}
		if i > 0 && all[i-1].Key == s.Key {
			return nil, errors.New("two tables' URLs give one key")
		}
	}
	return all, nil
}

// scrub keeps a value out of a decode error, which TOML words with the text it could not read.
func scrub(err error) error {
	var strict *toml.StrictMissingError
	if errors.As(err, &strict) {
		var at []string
		for _, e := range strict.Errors {
			row, _ := e.Position()
			key := e.Key()
			at = append(at, fmt.Sprintf("line %d: %s is a key that ws does not know", row, key[len(key)-1]))
		}
		return errors.New(strings.Join(at, "; "))
	}
	var de *toml.DecodeError
	if errors.As(err, &de) {
		row, _ := de.Position()
		return fmt.Errorf("line %d: not valid TOML, or a value of the wrong type", row)
	}
	return errors.New("not valid TOML, or a value of the wrong type")
}
