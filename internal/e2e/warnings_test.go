package e2e

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// The warnings check's cases, on lines that CI's runs printed. It must pass the clean ones, with
// mise's colors and with names that hold a word, and fail the warnings, naming each.

const clean = `Setting up liberror-perl (0.17030-1) ...
Setting up libgpg-error0:amd64 (1.55-2) ...
Unpacking libgpg-error-l10n (1.55-2) ...
Get:1 http://archive.ubuntu.com/ubuntu resolute/main amd64 liberror-perl all 0.17030-1 [25.6 kB]
main: Get:2 http://archive.ubuntu.com/ubuntu resolute/main amd64 git all 1:2.53.0-1 [4120 kB]
` + "\x1b[2mmise\x1b[0m" + ` bootstrap: package plugins
unchanged  package:ws:file/docker-resolved   installed (in-sync)  installed (in-sync)
ws unit write: service/base-sysctl: off on this machine, as its container is "yes"
invoke-rc.d: policy-rc.d denied execution of start.
Plan: 0 create, 0 update, 83 unchanged, 0 remove, 0 run, 0 unknown
`

// warned holds a line of each kind that the jobs' logs held, mise's in its colors.
const warned = "\x1b[33mmise\x1b[0m \x1b[33mWARN\x1b[0m  Plugin ws already installed\n" +
	`mise WARN  plugin ws in /usr/local/share/mise/plugins/ws overrides the system plugin
npm notice New major version of npm available! 11.19.1 -> 12.2.3
dpkg: warning: while removing docker-ce, directory '/usr/libexec/docker' not empty so not removed
update-alternatives: warning: skip creation of /usr/share/man/man1/lzma.1.gz
sysctl: setting key "kernel.sysrq", ignoring: Read-only file system
level=warning msg="WARNING: No cpuset support"
hint: Using 'master' as the name for the initial branch.
Unable to find image 'alpine:1.0.0' locally
W: Some index files failed to download.
E: Unable to locate package nonesuch
main: W: Some index files failed to download.
DEPRECATION: the key is deprecated
::warning::/usr/local/bin was runner:admin 775
mise ERROR runtime error: state/ws-binary fails
mv: cannot move '/etc/resolv.conf': Permission denied
dpkg-statoverride: warning: --update given but /var/log/chrony does not exist
`

// named is what the check says of a run that printed the one warning W: a warning.
const named = "the run printed 1 warning lines, which no run may print:\n> W: a warning"

// shown runs the command as a setup runs, its output shown, and gives its Result and what showed.
func shown(t *testing.T, args ...string) (Result, string) {
	t.Helper()
	var show bytes.Buffer
	return Cmd{Args: args, Show: &show}.Run(t.Context()), show.String()
}

// namedLines gives the lines that err names as warnings, less their "> ".
func namedLines(err error) []string {
	var lines []string
	if err == nil {
		return nil
	}
	for line := range strings.Lines(err.Error()) {
		if rest, ok := strings.CutPrefix(line, "> "); ok {
			lines = append(lines, strings.TrimSuffix(rest, "\n"))
		}
	}
	return lines
}

func TestTheWarningsCheck(t *testing.T) {
	t.Parallel()
	t.Run("a clean log passes", func(t *testing.T) {
		t.Parallel()
		r := Cmd{Args: []string{"cat"}, Stdin: strings.NewReader(clean)}.Run(t.Context())
		if err := r.Clean(0); err != nil {
			t.Error(err)
		}
	})
	t.Run("each warning fails, and is named", func(t *testing.T) {
		t.Parallel()
		r := Cmd{Args: []string{"cat"}, Stdin: strings.NewReader(clean + warned)}.Run(t.Context())
		want := strings.Split(strings.TrimSuffix(escape.ReplaceAllString(warned, ""), "\n"), "\n")
		err := r.Clean(0)
		if err == nil {
			t.Fatal("got no error, want one that names each warning")
		}
		if got := namedLines(err); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("got the lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("a command's status and output stay", func(t *testing.T) {
		t.Parallel()
		r, show := shown(t, "sh", "-c", "echo shown; exit 3")
		if err := r.Clean(3); err != nil {
			t.Error(err)
		}
		if show != "shown\n" || r.Stdout != "shown\n" {
			t.Errorf("got shown %q and stdout %q, want shown in both", show, r.Stdout)
		}
	})
	t.Run("a command's warning on its stderr fails it", func(t *testing.T) {
		t.Parallel()
		r, show := shown(t, "sh", "-c", `echo "W: a warning" >&2`)
		if err := Equal(show, "W: a warning\n"); err != nil {
			t.Errorf("shown: %v", err)
		}
		if err := r.Clean(0); err == nil || err.Error() != named {
			t.Errorf("got %v, want %q", err, named)
		}
		// Without Show, the warning is Stderr's.
		r = Run(t.Context(), "sh", "-c", `echo "W: a warning" >&2`)
		if err := r.Clean(0); err == nil || err.Error() != named {
			t.Errorf("stderr apart: got %v, want %q", err, named)
		}
	})
	// A plan's exit 2 is its answer, not a failure, so a warning fails it too. A failure keeps its own.
	t.Run("a plan's warning fails its exit 2", func(t *testing.T) {
		t.Parallel()
		r, _ := shown(t, "sh", "-c", `echo "W: a warning"; exit 2`)
		if err := r.Clean(2); err == nil || err.Error() != named {
			t.Errorf("got %v, want %q", err, named)
		}
	})
	t.Run("a failure's warning keeps its status", func(t *testing.T) {
		t.Parallel()
		r, _ := shown(t, "sh", "-c", `echo "W: a warning"; exit 3`)
		err := r.Clean(0)
		if err == nil || !strings.Contains(err.Error(), "exited 3, want exit 0") ||
			!strings.HasSuffix(err.Error(), "\n"+named) || errors.Is(err, ErrBound) {
			t.Errorf("got %v, want the exit 3 and then %q", err, named)
		}
	})
}
