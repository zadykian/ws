package client

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The cases that run mise bootstrap set up the Mac as the runbook does, by ws macos setup on the
// tree in /opt/ws as it stands.

// setting bounds a run of setup, whose first installs every tool and app. That run took 2 min 47 s
// in run 50017451154.
const setting = 10 * time.Minute

// tree puts this commit's tree in /opt/ws, root's as on a Mac, as setup's guard refuses a
// directory that others may change. It drops the role apps, whose casks each job would download,
// and desktop's wallpaper, which a runner with no screen cannot read.
func tree(ctx context.Context) error {
	for _, args := range [][]string{
		{"sudo", "mkdir", "-p", "/opt", "/usr/local/share"},
		{"sudo", "chown", "root:wheel", "/opt", "/usr/local/share"},
		{"sudo", "chmod", "755", "/opt", "/usr/local/share"},
		{"sudo", "rm", "-rf", "/opt/ws"},
		{"sudo", "mkdir", "-p", "/opt/ws"},
	} {
		if err := e2e.Run(ctx, args...).Exits(0); err != nil {
			return err
		}
	}
	archive := e2e.Run(ctx, "git", "archive", "HEAD")
	if err := archive.Exits(0); err != nil {
		return err
	}
	untar := e2e.Cmd{Args: []string{"sudo", "tar", "-x", "-C", "/opt/ws"}, Stdin: strings.NewReader(archive.Stdout)}
	if err := untar.Run(ctx).Exits(0); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"sudo", "rm", "-rf", "/opt/ws/macos/roles/apps"},
		{"sudo", "rm", "-f", "/opt/ws/macos/roles/desktop/units.toml.tmpl"},
		{"sudo", "sed", "-i", "", "-E", `/^"(brew:wallpaper|ws:state\/wallpaper)" =/d`,
			"/opt/ws/macos/roles/desktop/mise.macos.toml"},
		{"sudo", "chown", "-R", "root:wheel", "/opt/ws"},
		{"sudo", "chmod", "-R", "go-w", "/opt/ws"},
	} {
		if err := e2e.Run(ctx, args...).Exits(0); err != nil {
			return err
		}
	}
	return nil
}

// traceSudo writes the sudo that setup's and mise's runs find first on their PATH, in a directory
// that it gives. That sudo writes a line for each call to the directory's calls, which mark
// empties and calls counts.
func traceSudo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	sudo := "#!/bin/sh\nprintf \"sudo %s\\n\" \"$*\" | cut -c1-160 >>\"" + dir + "/calls\"\n" +
		"exec /usr/bin/sudo \"$@\"\n"
	e2e.Fatal(t, os.WriteFile(dir+"/sudo", []byte(sudo), 0o700)) //nolint:gosec // the user runs it
	return dir
}

// traced gives the command that runs as the user, with no terminal, from /, with the traced sudo
// first on its PATH. It shows its output.
func (m *mac) traced(bound time.Duration, args ...string) e2e.Cmd {
	args = append([]string{"env", "PATH=" + m.trace + ":" + os.Getenv("PATH")}, args...)
	return e2e.Cmd{Args: args, Bound: bound, Dir: "/", Show: os.Stdout}
}

// setup runs ws macos setup --in-place, which installs mise and runs mise bootstrap.
func (m *mac) setup(ctx context.Context) e2e.Result {
	return m.traced(setting, ws, "macos", "setup", "--in-place").Run(ctx)
}

// plan runs setup --plan, which exits 0 and 2 as mise's plan with --detailed-exitcode does.
func (m *mac) plan(ctx context.Context) e2e.Result {
	return m.traced(e2e.Bound, ws, "macos", "setup", "--in-place", "--plan").Run(ctx)
}

// mise gives mise -C /opt/ws/macos as the runbook runs it, with setup's sudo.
func (m *mac) mise(args ...string) e2e.Cmd {
	return m.traced(e2e.Bound, append([]string{"mise", "-C", "/opt/ws/macos"}, args...)...)
}

// boots runs mise bootstrap, which must pass, and its plan, which must then change nothing.
func (m *mac) boots(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("mise bootstrap failed: %w", err))
	}
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan after mise bootstrap: %w", err))
	}
}

// locks is where the tree in /opt/ws holds the Mac's locks, each tool's pin.
const locks = "/opt/ws/macos/mise"

// which gives the path of mise's tool for /opt/ws, as mise which prints it from /.
func which(ctx context.Context, tool string) (string, error) {
	r := e2e.Cmd{Args: []string{"mise", "-C", "/opt/ws/macos", "which", tool}, Dir: "/"}.Run(ctx)
	if err := r.Exits(0); err != nil {
		return "", fmt.Errorf("mise has no %s for /opt/ws: %w", tool, err)
	}
	return r.Text(), nil
}

// locked gives the version of the tool's first entry in the Mac's locks in dir: the shared file's,
// then the env's. So a case holds no copy of the pin.
func locked(dir, tool string) (string, error) {
	for _, file := range []string{"mise.lock", "mise.macos.lock"} {
		text, err := read(dir + "/" + file)
		if err != nil {
			return "", err
		}
		found := false
		for line := range strings.Lines(text) {
			line = strings.TrimSuffix(line, "\n")
			switch {
			case line == "[[tools."+tool+"]]" || line == `[[tools."`+tool+`"]]`:
				found = true
			case found && strings.HasPrefix(line, "version = "):
				f := strings.Fields(line)
				if len(f) < 3 {
					return "", nil
				}
				return strings.ReplaceAll(f[2], `"`, ""), nil
			case found && strings.HasPrefix(line, "["):
				found = false
			}
		}
	}
	return "", fmt.Errorf("the Mac's lock holds no %s", tool)
}

// cask holds where mise's packages status names the cask as a package that mise manages. mise's
// casks need no Homebrew.
func (m *mac) cask(ctx context.Context, cask string) error {
	status := m.mise("bootstrap", "packages", "status", "--json")
	status.Show = nil
	r := status.Run(ctx)
	if err := r.Exits(0); err != nil {
		return err
	}
	by, err := managers(r.Stdout, cask)
	if err != nil {
		return err
	}
	if !slices.Contains(by, any("mise")) {
		return fmt.Errorf("mise's packages status names no cask %s that mise manages: its managed_by %v", cask, by)
	}
	return nil
}

// managers gives the managed_by of each object in mise's packages status that holds the cask's
// name as a value, bare or as brew-cask:NAME.
func managers(status, cask string) ([]any, error) {
	var v any
	if err := json.Unmarshal([]byte(status), &v); err != nil {
		return nil, fmt.Errorf("mise's packages status: %w", err)
	}
	var by []any
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for _, x := range v {
				if x == cask || x == "brew-cask:"+cask {
					by = append(by, v["managed_by"])
					break
				}
			}
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(v)
	return by, nil
}

// mark empties the list of sudo's calls.
func (m *mac) mark() error {
	return os.WriteFile(m.trace+"/calls", nil, 0o600)
}

// calls gives the number of sudo's calls since mark, and logs the most frequent.
func (m *mac) calls(t *testing.T) (int, error) {
	t.Helper()
	text, err := read(m.trace + "/calls")
	if err != nil {
		return 0, err
	}
	counts := map[string]int{}
	for line := range strings.Lines(text) {
		counts[strings.TrimSuffix(line, "\n")]++
	}
	lines := slices.Collect(maps.Keys(counts))
	slices.SortFunc(lines, func(a, b string) int { return cmp.Or(counts[b]-counts[a], strings.Compare(a, b)) })
	for _, line := range lines[:min(len(lines), 12)] {
		t.Logf("%7d %s", counts[line], line)
	}
	return strings.Count(text, "\n"), nil
}

func TestManagersNamesEachObjectThatHoldsTheCask(t *testing.T) {
	t.Parallel()
	status := `{"packages": [{"name": "brew-cask:zed", "managed_by": "mise"},
		{"name": "tailscale-app", "managed_by": "brew"}, {"name": "zed-preview", "managed_by": "brew"}]}`
	for cask, want := range map[string]string{"zed": "[mise]", "tailscale-app": "[brew]", "rex-app": "[]"} {
		by, err := managers(status, cask)
		e2e.Fatal(t, err)
		if err := e2e.Equal(fmt.Sprint(by), want); err != nil {
			t.Errorf("%s: %v", cask, err)
		}
	}
}

func TestLockedReadsEachLockOfTheMac(t *testing.T) {
	t.Parallel()
	pin := regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	for _, tool := range []string{"go", "node", "github:jdx/fnox", "age-plugin-yubikey", "github:zadykian/pinward"} {
		got, err := locked("../../macos/mise", tool)
		if err != nil {
			t.Errorf("%s: %v", tool, err)
		} else if !pin.MatchString(got) {
			t.Errorf("%s: got %q, want a version", tool, got)
		}
	}
	if got, err := locked("../../macos/mise", "nonesuch"); err == nil {
		t.Errorf("a tool of no lock: got %q", got)
	}
}
