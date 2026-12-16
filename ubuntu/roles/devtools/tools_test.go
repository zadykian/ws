package devtools_test

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/devtools"
)

// version is the version that [tools] pins for the tool.
func (c miseConfig) version(t *testing.T, tool string) string {
	switch v := c.Tools[tool].(type) {
	case string:
		return v
	case map[string]any:
		if s, ok := v["version"].(string); ok {
			return s
		}
	}
	t.Fatalf("[tools] pins no version of %s: %v", tool, c.Tools[tool])
	return ""
}

// fakePins is the role's mise.toml that the tests load: the shared tools at a version of their own.
const fakePins = `[tools]
go = "VERSION"
"go:golang.org/x/tools/gopls" = "VERSION"
node = "VERSION"
"github:supabase-community/postgres-language-server" = "VERSION"
"github:docker/docker-language-server" = "VERSION"
`

// pinned is the version that the tests' role pins for the tool: fakePins's, or the guest file's.
func pinned(t *testing.T, tool string) string {
	var c miseConfig
	if err := toml.Unmarshal([]byte(fakePins), &c); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Tools[tool]; ok {
		return c.version(t, tool)
	}
	return readConfig(t).version(t, tool)
}

// installs is where mise puts a tool, under root's data directory, which mise takes by default.
const installs = "/root/.local/share/mise/installs/"

// links names each link unit's tool in [tools], and the path of the program below its version's
// directory.
var links = map[string]struct{ tool, below string }{
	"devtools-go":        {"go", ""},
	"devtools-gopls":     {"go:golang.org/x/tools/gopls", "/bin/gopls"},
	"devtools-dlv":       {"go:github.com/go-delve/delve/cmd/dlv", "/bin/dlv"},
	"devtools-node":      {"node", "/bin/node"},
	"devtools-node-npm":  {"node", "/bin/npm"},
	"devtools-node-npx":  {"node", "/bin/npx"},
	"devtools-pgls":      {"github:supabase-community/postgres-language-server", "/postgres-language-server"},
	"devtools-docker-ls": {"github:docker/docker-language-server", "/docker-language-server"},
}

// linkOf writes the unit file/NAME on a guest, and returns the path of the link it makes and its
// target.
func linkOf(t *testing.T, name string) (string, string) {
	m, e := machine(t)
	m.Dirs["/usr/local"], m.Dirs["/usr/local/bin"] = 0o755, 0o755
	us := units(t, e, "file/"+name)
	if len(us) != 1 {
		t.Fatalf("no unit file/%s", name)
	}
	if after := us[0].Step.WaitsOn(); after != "" {
		t.Errorf("%s waits on %q, want nothing", name, after)
	}
	write(t, e, us)
	if len(m.Links) != 1 {
		t.Fatalf("file/%s made the links %v, want one", name, m.Links)
	}
	for path, target := range m.Links {
		return path, target
	}
	return "", ""
}

// A link renders the version that [tools] pins, in the directory that mise names: the tool's name
// with each ':', '/' and '.' made '-'.
func TestDevtoolsLinksRenderTheToolsPins(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(text), "link = '"+installs); n != len(links) {
		t.Errorf("%d links into mise's tools, want %d", n, len(links))
	}
	c := readConfig(t)
	dir := strings.NewReplacer(":", "-", "/", "-", ".", "-")
	for name, l := range links {
		if _, got := linkOf(t, name); got != installs+dir.Replace(l.tool)+"/"+pinned(t, l.tool)+l.below {
			t.Errorf("%s links to %q, want %s's directory at its pin", name, got, l.tool)
		}
		if c.Bootstrap.Packages["ws:file/"+name] != "in-sync" {
			t.Errorf("mise.guest.toml lacks ws:file/%s", name)
		}
	}
}

// The editors name the servers by the links' paths.
func TestServerPathsAreTheLinks(t *testing.T) {
	t.Parallel()
	paths := devtools.ServerPaths("/home/u")
	for server, unit := range map[string]string{
		"gopls":                    "devtools-gopls",
		"postgres-language-server": "devtools-pgls",
		"docker-language-server":   "devtools-docker-ls",
	} {
		if got, _ := linkOf(t, unit); got != paths[server] {
			t.Errorf("%s is at %q, but ServerPaths names %q", unit, got, paths[server])
		}
	}
	if dlv, _ := linkOf(t, "devtools-dlv"); dlv != devtools.DlvPath {
		t.Errorf("dlv at %q, want %s", dlv, devtools.DlvPath)
	}
	if node, _ := linkOf(t, "devtools-node"); node != devtools.NodePath {
		t.Errorf("node at %q, want %s", node, devtools.NodePath)
	}
	if npm, _ := linkOf(t, "devtools-node-npm"); npm != devtools.NpmPath {
		t.Errorf("npm at %q, want %s", npm, devtools.NpmPath)
	}
	if goDir, _ := linkOf(t, "devtools-go"); goDir != "/usr/local/go" {
		t.Errorf("go at %q, want /usr/local/go", goDir)
	}
}

// The role's own mise.toml, the shared file, pins each tool that a link names beside the guest's
// file, so each link writes.
func TestTheRolesPinsNameEachLinkedTool(t *testing.T) {
	t.Parallel()
	pins, err := os.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	_, e := machine(t)
	all, err := kind.Load(e, roleWith(t, pins))
	if err != nil {
		t.Fatal(err)
	}
	for name := range links {
		i := slices.IndexFunc(all, func(u kind.Unit) bool { return u.Name == "file/"+name })
		if i < 0 {
			t.Errorf("no unit file/%s", name)
		} else if _, err := all[i].Step.Plan(t.Context()); err != nil {
			t.Errorf("file/%s: %v", name, err)
		}
	}
}

// lockEntry is a tool's entry in mise's lock: its version, and the platforms' tables beside it.
type lockEntry map[string]any

// guestLocks are the guest's locks by the role file whose pins each holds.
var guestLocks = map[string]string{
	"mise.toml":       "../../guest/mise/mise.lock",
	"mise.guest.toml": "../../guest/mise/mise.guest.lock",
}

// Each lock holds each tool of its file at its version, under the tree's locked = true. A
// download's entry holds its url and SHA-256 for both platforms. The locks hold other roles' tools
// too, so the sides' TestSideLocksHoldEachPinnedTool counts them.
func TestDevtoolsLockHoldsEachTool(t *testing.T) {
	t.Parallel()
	// Go, Node and the github: tools download a file, and the go: tools, built from source, carry
	// the version alone.
	downloads := map[string]bool{
		"go":   true,
		"node": true,
		"github:supabase-community/postgres-language-server": true,
		"github:docker/docker-language-server":               true,
	}
	sha := regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	for file, path := range guestLocks {
		text, err := os.ReadFile(path) //nolint:gosec // a lock of the tree, named above
		if err != nil {
			t.Fatal(err)
		}
		var lock struct {
			Tools map[string][]lockEntry `toml:"tools"`
		}
		if err := toml.Unmarshal(text, &lock); err != nil {
			t.Fatal(err)
		}
		c := readMise(t, file)
		for tool := range c.Tools {
			entries := lock.Tools[tool]
			if len(entries) != 1 || entries[0]["version"] != c.version(t, tool) {
				t.Errorf("%s: %s holds %v, want one entry at %s", tool, path, entries, c.version(t, tool))
				continue
			}
			download := downloads[tool]
			for _, platform := range []string{"linux-x64", "linux-arm64"} {
				p, _ := entries[0]["platforms."+platform].(map[string]any)
				switch {
				case !download && p != nil:
					t.Errorf("%s: %s has a download, want the version alone", tool, platform)
				case !download:
				case p == nil || !sha.MatchString(fmt.Sprint(p["checksum"])) || p["url"] == nil:
					t.Errorf("%s: %s has %v, want a url and a sha256", tool, platform, p)
				}
			}
		}
	}
}
