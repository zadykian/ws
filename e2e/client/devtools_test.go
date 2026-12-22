package client

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// login runs the script in a zsh login shell with only a home and env's settings, as a new
// terminal's. It runs from dir, or from the test's directory where dir is empty.
func (m *mac) login(ctx context.Context, dir, script string, env ...string) e2e.Result {
	args := append(append([]string{"env", "-i", "HOME=" + m.home}, env...), "zsh", "-lc", script)
	return e2e.Cmd{Args: args, Dir: dir}.Run(ctx)
}

// loginText gives what the script prints in a login shell, as login runs it, or nothing where it
// fails. Its error is that of a shell that did not run to its end.
func (m *mac) loginText(ctx context.Context, dir, script string, env ...string) (string, error) {
	r := m.login(ctx, dir, script, env...)
	if err := r.Ended(); err != nil || r.Code != 0 {
		return "", err
	}
	return r.Text(), nil
}

// devtools checks devtools' tools, as a login shell finds them.
func (m *mac) devtools(t *testing.T) {
	ctx := t.Context()
	goPin, err := locked(locks, "go")
	if err != nil {
		e2e.Error(t, err)
		return
	}
	nodePin, err := locked(locks, "node")
	if err != nil {
		e2e.Error(t, err)
		return
	}
	if link, err := os.Readlink("/usr/local/go"); err != nil || link != m.home+"/.local/share/mise/installs/go/"+goPin {
		e2e.Error(t, errors.Join(fmt.Errorf("/usr/local/go does not link to mise's Go %s: it links to %q", goPin, link), err))
	}
	// Asked from the home directory: in a module whose go.mod names a newer Go, go would fetch that
	// toolchain and print its version, as it does in this clone.
	if got, err := m.loginText(ctx, m.home, "go version"); err != nil {
		e2e.Error(t, err)
	} else if err := e2e.Equal(got, "go version go"+goPin+" darwin/arm64"); err != nil {
		e2e.Error(t, fmt.Errorf("a login shell's go: %w", err))
	}
	for _, tool := range []string{"gpg", "pinentry-mac", "ykman", "fd", "rg", "tokei", "tree", "pwgen"} {
		if r := m.login(ctx, "", "command -v "+tool); r.Ended() != nil {
			e2e.Error(t, r.Ended())
		} else if !lineIn(r.Stdout, "/opt/homebrew/bin/"+tool) {
			e2e.Error(t, fmt.Errorf("a login shell's %s is not Homebrew's in /opt/homebrew/bin: %q", tool, r.Text()))
		}
	}
	// jq is Apple's, as /etc/paths puts /usr/bin first (macos/roles/devtools/README.md#the-path). The
	// shell reads the system's startup files alone, as the runner's own may put /opt/homebrew/bin
	// first.
	zdotdir := "ZDOTDIR=" + t.TempDir()
	if got, err := m.loginText(ctx, "", "command -v jq", zdotdir); err != nil {
		e2e.Error(t, err)
	} else if err := e2e.Equal(got, "/usr/bin/jq"); err != nil {
		e2e.Error(t, fmt.Errorf("a login shell's jq is not Apple's: %w", err))
	}
	// The guest's language servers that mise installs, each a program under the user's installs.
	for _, tool := range []string{"gopls", "postgres-language-server", "docker-language-server"} {
		from, err := which(ctx, tool)
		if err != nil {
			e2e.Error(t, err)
			continue
		}
		ok := strings.HasPrefix(from, m.home+"/.local/share/mise/installs/")
		if ok {
			ok, err = executable(ctx, from)
		}
		if err != nil {
			e2e.Error(t, err)
		} else if !ok {
			e2e.Error(t, fmt.Errorf("mise's %s for /opt/ws is %q, no program in the user's installs", tool, from))
		}
	}
	// The npm servers of the guest's lock, which npm ci put in the user's home under mise's Node.
	servers := m.home + "/.local/lib/language-servers"
	tools := []string{"vscode-html-language-server", "docker-langserver"}
	for _, tool := range tools {
		if ok, err := executable(ctx, servers+"/node_modules/.bin/"+tool); err != nil {
			e2e.Error(t, err)
		} else if !ok {
			e2e.Error(t, fmt.Errorf("npm ci put no %s in %s", tool, servers))
		}
	}
	sums := e2e.Cmd{Args: []string{"shasum", "-a", "256", "-c", "-s", "node_modules/.ws-sha256"}, Dir: servers}
	if err := sums.Run(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("%s/node_modules/.ws-sha256 does not hold the sums of its two files: %w", servers, err))
	}
	// Each server starts by env node: a login shell's node is the link to mise's locked Node, from
	// the system's startup files alone. With no stream named, a server stops on an error that names
	// --stdio. The command's bound stands for the shell's alarm, as macOS has no timeout.
	node := ""
	r := m.login(ctx, "", "command -v node; node --version", zdotdir)
	if r.Code == 0 {
		node = strings.ReplaceAll(r.Stdout, "\n", " ")
	}
	if err := r.Ended(); err != nil {
		e2e.Error(t, err)
	} else if err := e2e.Equal(node, "/usr/local/bin/node v"+nodePin+" "); err != nil {
		e2e.Error(t, fmt.Errorf("a login shell's node is not mise's v%s by /usr/local/bin/node: %w", nodePin, err))
	}
	for _, tool := range tools {
		script := "'" + servers + "/node_modules/.bin/" + tool + "'"
		e2e.Error(t, startsWithStdio(m.login(ctx, "", script, zdotdir), tool))
	}
	e2e.Error(t, stats(ctx, m.home+"/.gnupg", "%Lp", "700"))
	for _, line := range []string{"enable-ssh-support", "pinentry-program /opt/homebrew/bin/pinentry-mac"} {
		e2e.Error(t, hasLine(m.home+"/.gnupg/gpg-agent.conf", line))
	}
	// ykman runs, and gpg's agent answers, as gpg-connect-agent starts it: no check above runs either.
	for _, script := range []string{"ykman --version", "gpg-connect-agent /bye"} {
		e2e.Error(t, m.login(ctx, "", script).Exits(0))
	}
}

// startsWithStdio holds where the language server's output names --stdio, as it does where it
// starts with no stream named.
func startsWithStdio(r e2e.Result, server string) error {
	if err := r.Ended(); err != nil {
		return err
	}
	if !strings.Contains(r.Stdout+r.Stderr, "--stdio") {
		first, _, _ := strings.Cut(r.Stdout+r.Stderr, "\n")
		return fmt.Errorf("%s did not start: %s", server, first)
	}
	return nil
}

// executable holds where the path is a file that the user may run, as test -x does. Its error is
// that of a test that did not run to its end.
func executable(ctx context.Context, path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	r := e2e.Run(ctx, "test", "-x", path)
	return r.Code == 0, r.Ended()
}

// docker checks docker's formulae and config. colima start stays by hand, so the runner starts no
// machine, and the case asks the command line alone.
func (m *mac) docker(t *testing.T) {
	ctx := t.Context()
	for _, tool := range []string{"docker", "colima", "docker-credential-osxkeychain"} {
		if r := m.login(ctx, "", "command -v "+tool); r.Ended() != nil {
			e2e.Error(t, r.Ended())
		} else if !lineIn(r.Stdout, "/opt/homebrew/bin/"+tool) {
			e2e.Error(t, fmt.Errorf("a login shell's %s is not Homebrew's in /opt/homebrew/bin: %q", tool, r.Text()))
		}
	}
	for _, plugin := range []string{"compose", "buildx"} {
		if err := m.login(ctx, "", "docker "+plugin+" version").Exits(0); err != nil {
			e2e.Error(t, fmt.Errorf("docker %s version failed in a login shell, so the plugin is not found: %w", plugin, err))
		}
	}
	config := m.home + "/.docker/config.json"
	var got struct {
		Dirs  []string `json:"cliPluginsExtraDirs"`
		Store string   `json:"credsStore"`
	}
	if text, err := read(config); err != nil {
		e2e.Error(t, err)
	} else if err := json.Unmarshal([]byte(text), &got); err != nil {
		e2e.Error(t, fmt.Errorf("%s: %w", config, err))
	} else if !slices.Equal(got.Dirs, []string{"/opt/homebrew/lib/docker/cli-plugins"}) || got.Store != "osxkeychain" {
		e2e.Error(t, fmt.Errorf("%s does not name the plugins and osxkeychain: cliPluginsExtraDirs %q, credsStore %q",
			config, got.Dirs, got.Store))
	}
	e2e.Error(t, stats(ctx, config, "%Lp", "600"))
	// colima answers, then docker and its two plugins, each in turn: the checks above find colima alone.
	for _, script := range []string{"colima version", "docker --version", "docker compose version", "docker buildx version"} {
		if err := m.login(ctx, "", script).Exits(0); err != nil {
			e2e.Error(t, err)
			break
		}
	}
}

// usage matches the line of ws's help that starts its usage.
var usage = regexp.MustCompile(`(?m)^Usage:`)

// wsBuild checks the tree's build of ws in /usr/local/bin.
func (m *mac) wsBuild(t *testing.T) {
	ctx := t.Context()
	r := e2e.Run(ctx, ws)
	t.Log(r.Stdout)
	e2e.Error(t, r.Exits(0))
	if !usage.MatchString(r.Stdout) {
		e2e.Error(t, errors.New("ws prints no usage"))
	}
	e2e.Error(t, shown(ctx, ws, "nonesuch").Exits(2))
}

// dotnet checks dotnet's SDKs, root's, on a login shell's PATH, and the user's
// roslyn-language-server.
func (m *mac) dotnet(t *testing.T) {
	ctx := t.Context()
	// The SDKs that the role's link to internal/dotnet/sdks.toml pins, in the order and form that
	// dotnet lists them.
	want, err := pinnedSDKs("/opt/ws/macos/roles/dotnet/files/sdks.toml")
	e2e.Error(t, err)
	var sdks []string
	r := e2e.Run(ctx, "/usr/local/share/dotnet/dotnet", "--list-sdks")
	e2e.Error(t, r.Exits(0))
	for line := range strings.Lines(r.Stdout) {
		first, _, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		sdks = append(sdks, first)
	}
	if len(want) == 0 || !slices.Equal(sdks, want) {
		e2e.Error(t, fmt.Errorf("dotnet lists the SDKs %q; want %q alone", sdks, want))
	}
	e2e.Error(t, stats(ctx, "/usr/local/share/dotnet/dotnet", "%u", "0"))
	e2e.Error(t, holds("/etc/paths.d/dotnet", "/usr/local/share/dotnet"))
	// C#'s language server, the user's .NET tool, must find .NET in /usr/local/share/dotnet with no
	// DOTNET_ROOT: with no argument, it prints a usage that names --stdio. The command's bound stands
	// for the shell's alarm, as macOS has no timeout.
	server := m.home + "/.dotnet/tools/roslyn-language-server"
	e2e.Error(t, startsWithStdio(joined(ctx, "env", "-u", "DOTNET_ROOT", server), server))
}

// pinnedSDKs gives the versions of the SDKs that the file pins, each [[sdk]]'s, from the oldest.
func pinnedSDKs(path string) ([]string, error) {
	text, err := read(path)
	if err != nil {
		return nil, err
	}
	var versions []string
	in := false
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "[[sdk]]":
			in = true
		case strings.HasPrefix(line, "["):
			in = false
		case in && strings.HasPrefix(line, "version = "):
			if f := strings.Fields(line); len(f) > 2 {
				versions = append(versions, strings.ReplaceAll(f[2], `"`, ""))
			}
		}
	}
	slices.SortStableFunc(versions, func(a, b string) int {
		x, y := strings.Split(a, "."), strings.Split(b, ".")
		for i := range 3 {
			if c := cmp.Compare(part(x, i), part(y, i)); c != 0 {
				return c
			}
		}
		return 0
	})
	return versions, nil
}

// part gives the number of a version's ith part, as sort -n reads it.
func part(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	n, _ := strconv.Atoi(parts[i])
	return n
}

func TestPinnedSDKsListsEachSDKFromTheOldest(t *testing.T) {
	t.Parallel()
	path := t.TempDir() + "/sdks.toml"
	text := "# SDKs\n\n[[sdk]]\nversion = \"10.0.404\"\n\n[sdk.sha256]\nversion = \"1.0.0\"\n\n" +
		"[[sdk]]\nversion = \"9.0.1\"\n\n[[sdk]]\nversion = \"10.0.100\"\n"
	e2e.Fatal(t, os.WriteFile(path, []byte(text), 0o600))
	got, err := pinnedSDKs(path)
	e2e.Fatal(t, err)
	if want := []string{"9.0.1", "10.0.100", "10.0.404"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
