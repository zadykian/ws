package git

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/etcws"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// TokensVar is the secret input of git's tokens for servers besides GitHub. The host's secrets task
// seals it for the git proxy of the guest of WS_IKEWARD_VIA_HOST, which adds each server's token.
const TokensVar = "WS_GIT_TOKENS" //nolint:gosec // G101: a variable's name, no credential

// gitFiles is the template of the routes' include.
//
//go:embed files/tokens.gitconfig.tmpl
var gitFiles embed.FS

// tokensPath holds the routes of git's other servers to the git proxy. Its name stays, so that the
// include of /etc/ws/gitconfig and the file of old keep one path.
const tokensPath = etcws.Dir + "/tokens.gitconfig"

// A URL goes into a line of tokens.gitconfig. A quote or a backslash would break it. A hash or a
// semicolon would cut it short, as git reads the rest as a comment. A key is the git proxy's route,
// which values.GitServerKey gives.
var (
	urlPattern = regexp.MustCompile(`^https://[^\s\p{Z}\v"\\#;]+[^/\s\p{Z}\v"\\#;]$`)
	keyPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// route is one server of values.GitServersFile, whose URL git sends to the git proxy by its key.
type route struct{ URL, Key string }

// readRoutes reads values.GitServersFile, which the host pushes to the guest of WS_IKEWARD_VIA_HOST
// alone, sorted by URL. A missing file is no server. It refuses a key that ws does not know, and a
// URL or a key off its form.
func readRoutes(m effect.Machine) ([]route, error) {
	text, err := m.ReadFile(values.GitServersFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f values.GitServers
	d := toml.NewDecoder(bytes.NewReader(text))
	d.DisallowUnknownFields()
	if err := d.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: not valid TOML, or a key that ws does not know", values.GitServersFile)
	}
	var all []route
	for _, s := range f.Server {
		if !urlPattern.MatchString(s.URL) || !keyPattern.MatchString(s.Key) {
			return nil, fmt.Errorf("%s: each server needs a URL of https:// with no trailing /, spaces, quotes, "+
				"backslashes, # or ;, and a key of letters, digits, ., _ and -", values.GitServersFile)
		}
		all = append(all, route{URL: s.URL, Key: s.Key})
	}
	slices.SortFunc(all, func(a, b route) int { return strings.Compare(a.URL, b.URL) })
	return all, nil
}

// Routes is /etc/ws/tokens.gitconfig: each server of values.GitServersFile led to the git proxy's
// route of its key, by url.insteadOf. It names no token and no program
// (ubuntu/roles/git/README.md#git-credentials). The file follows the servers file whole, and goes
// without it.
type Routes struct {
	M effect.Machine
	A account.Account
}

// Plan reads the servers, and refuses them before any write.
func (r Routes) Plan(ctx context.Context) ([]resource.Change, error) {
	routes, err := readRoutes(r.M)
	if err != nil {
		return nil, err
	}
	if len(routes) == 0 {
		return file.Absent{M: r.M, Path: tokensPath}.Plan(ctx)
	}
	content, err := resource.Render(gitFiles, "files/tokens.gitconfig.tmpl", struct {
		Address string
		Routes  []route
	}{handles.GitProxyGit.Port, routes})
	if err != nil {
		return nil, err
	}
	return file.Validated{File: file.File{M: r.M, Path: tokensPath, Content: content, Mode: 0o644},
		Check: configCheck}.Plan(ctx)
}

// configCheck is the command that has git read a config file before it replaces the old one.
func configCheck(path string) (string, []string) {
	return "git", []string{"config", "--file", path, "--name-only", "--list"}
}
