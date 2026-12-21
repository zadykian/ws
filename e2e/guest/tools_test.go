package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// tools checks what main runs past the setup: neither SigNoz nor Tailscale, and git, the CLI tools,
// node and dotnet as ws installs them. Then the plans that must fail, and the values file.
func tools(t *testing.T) {
	t.Helper()
	e2e.Check(t, "the guest holds no /opt/signoz", absent("/opt/signoz"))
	e2e.Check(t, "the guest holds no tailscale0", refused("ip", "link", "show", "tailscale0"))
	e2e.Check(t, "git is 2.54 or above, from the git-core PPA", gitFromPPA)
	e2e.Check(t, "fd is Ubuntu's fdfind by base's link, and fd, jq, tokei and tree run", cliTools)
	// devtools links node, npm and npx to mise's Node (ubuntu/roles/devtools/README.md#the-npm-servers).
	e2e.Check(t, "node, npm and npx run mise's Node by devtools' links", miseNode)
	e2e.Check(t, "dotnet lists devtools' SDKs alone, which roslyn-language-server finds", dotnet)
	// What the runs wrote, which needs no container. The values file, which the host pushed and
	// compares with its own.
	e2e.Must(t, "the plans that must fail do", failingPlans)
	e2e.Check(t, "the values file is root's at 600", printing("0:0 600", "stat", "-c", "%u:%g %a", "/etc/ws/values.yml"))
	e2e.Check(t, "4 fail2ban of main runs its sshd jail", jailUp)
}

// absent is a case whose path does not exist, as the shell's ! test -e wanted.
func absent(path string) func(context.Context) error {
	return func(context.Context) error {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%s exists", path)
		}
		return nil
	}
}

// gitVersion matches git version's line, its major and minor version.
var gitVersion = regexp.MustCompile(`(?m)^git version ([0-9]+)\.([0-9]+)`)

// gitFromPPA holds where git is 2.54 or above, from the git-core PPA, whose source mise wrote.
// Hooks in git's config came in git 2.54, which Ubuntu 26.04 lacks.
func gitFromPPA(ctx context.Context) error {
	out, err := text(ctx, "git", "version")
	if err != nil {
		return err
	}
	m := gitVersion.FindStringSubmatch(out)
	if m == nil || !atLeast(m[1], m[2], 2, 54) {
		return fmt.Errorf("git version printed %q, want 2.54 or above", out)
	}
	source := "/etc/apt/sources.list.d/mise-git-core.sources"
	if info, err := os.Stat(source); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s is no file", source)
	}
	pkg, err := text(ctx, "dpkg-query", "-W", "git")
	if err != nil {
		return err
	}
	if !strings.Contains(pkg, "ppa") {
		return fmt.Errorf("dpkg-query -W git: got %q, want a version of the PPA's", pkg)
	}
	return nil
}

// atLeast holds where the version major.minor is at least wantMajor.wantMinor.
func atLeast(major, minor string, wantMajor, wantMinor int) bool {
	a, errA := strconv.Atoi(major)
	b, errB := strconv.Atoi(minor)
	if errA != nil || errB != nil {
		return false
	}
	return a > wantMajor || a == wantMajor && b >= wantMinor
}

// cliTools holds where fd, jq, tokei and tree run by the names they have on the Mac. Ubuntu names
// fd's program fdfind, and base's link gives it fd's name (ubuntu/roles/base/README.md#use).
func cliTools(ctx context.Context) error {
	link, err := os.Readlink("/usr/local/bin/fd")
	if err != nil {
		return err
	}
	found, err := exec.LookPath("fd")
	if err := errors.Join(err, e2e.Equal(link, "/usr/bin/fdfind"), e2e.Equal(found, "/usr/local/bin/fd")); err != nil {
		return fmt.Errorf("fd's link and the fd on PATH: %w", err)
	}
	for _, tool := range []string{"fd", "jq", "tokei", "tree"} {
		if err := e2e.Run(ctx, tool, "--version").Exits(0); err != nil {
			return err
		}
	}
	return nil
}

// miseNode holds where node's link leads into mise's installs of Node, and node, npm and npx run.
func miseNode(ctx context.Context) error {
	link, err := os.Readlink("/usr/local/bin/node")
	if err != nil {
		return err
	}
	if !globbed(link, "/root/.local/share/mise/installs/node/", "/bin/node") {
		return fmt.Errorf("/usr/local/bin/node leads to %s, want /root/.local/share/mise/installs/node/*/bin/node", link)
	}
	for _, tool := range []string{"node", "npm", "npx"} {
		if err := e2e.Run(ctx, tool, "-v").Exits(0); err != nil {
			return err
		}
	}
	return nil
}

// globbed holds where text matches prefix*suffix, as bash's [[ == ]] does, whose * takes a slash.
func globbed(text, prefix, suffix string) bool {
	return len(text) >= len(prefix)+len(suffix) && strings.HasPrefix(text, prefix) && strings.HasSuffix(text, suffix)
}

// sdks is the file of .NET's SDKs that devtools' link to internal/dotnet/sdks.toml names.
const sdks = "/opt/ws/ubuntu/roles/devtools/files/dotnet/sdks.toml"

// dotnet holds where dotnet lists the SDKs that the tree pins, alone, and roslyn-language-server's
// own program finds that .NET with no DOTNET_ROOT, as its usage names --stdio.
func dotnet(ctx context.Context) error {
	pins, err := os.ReadFile(sdks)
	if err != nil {
		return err
	}
	want := pinnedSDKs(string(pins))
	out, err := text(ctx, "dotnet", "--list-sdks")
	if err != nil {
		return err
	}
	var got []string
	for line := range strings.Lines(out) {
		version, _, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		got = append(got, version)
	}
	if len(want) == 0 || !slices.Equal(got, want) {
		return fmt.Errorf("SDKs: got %q, want %q", got, want)
	}
	// Its run ends where it finds no input, or at the bound: either way its output answers.
	r := e2e.Cmd{Args: []string{"env", "-u", "DOTNET_ROOT", "/root/.dotnet/tools/roslyn-language-server"},
		Show: io.Discard}.Run(ctx)
	if !strings.Contains(r.Stdout, "--stdio") {
		return fmt.Errorf("roslyn-language-server printed no --stdio:\n%s", r.Stdout)
	}
	return nil
}

// pinnedSDKs gives the versions of the [[sdk]] tables of sdks.toml, ordered as dotnet lists them:
// by each of their first three numbers.
func pinnedSDKs(toml string) []string {
	var versions []string
	in := false
	for line := range strings.Lines(toml) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "[[sdk]]":
			in = true
		case strings.HasPrefix(line, "["):
			in = false
		case in && strings.HasPrefix(line, "version = "):
			if fields := strings.Fields(line); len(fields) > 2 {
				versions = append(versions, strings.ReplaceAll(fields[2], `"`, ""))
			}
		}
	}
	slices.SortStableFunc(versions, func(a, b string) int {
		as, bs := strings.Split(a, "."), strings.Split(b, ".")
		for i := range 3 {
			if c := leading(as, i) - leading(bs, i); c != 0 {
				return c
			}
		}
		return strings.Compare(a, b)
	})
	return versions
}

// leading gives the number that the field i of fields starts with, as sort -n reads it: 0 where
// it holds none.
func leading(fields []string, i int) int {
	if i >= len(fields) {
		return 0
	}
	end := 0
	for end < len(fields[i]) && fields[i][end] >= '0' && fields[i][end] <= '9' {
		end++
	}
	n, _ := strconv.Atoi(fields[i][:end])
	return n
}
