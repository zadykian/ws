package devtools_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

// gpgMac is a directory that stands for the Mac's /opt/homebrew, /etc/ws and ~/.gnupg, with
// a stand-in for gpgconf, which logs its arguments.
type gpgMac struct {
	dir string
	env []string
}

func newGpgMac(t *testing.T) gpgMac {
	g := gpgMac{dir: t.TempDir()}
	for _, d := range []string{"brew/bin", "brew/libexec", "root", "gnupg"} {
		if err := os.MkdirAll(filepath.Join(g.dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	g.env = []string{"PATH=/usr/bin:/bin", "FAIL=none"}
	effecttest.WriteProgram(t, g.dir+"/brew/bin/gpgconf", "#!/bin/sh\n"+
		"[ \"$*\" = '--list-dirs libexecdir' ] && echo "+g.dir+"/brew/libexec && exit\n"+
		"echo \"$*\" >>"+g.dir+"/log\n[ \"$1\" != \"$FAIL\" ]\n")
	for _, f := range []string{"root/scdaemon", "gnupg/gpg-agent.conf", "gnupg/scdaemon.conf"} {
		g.write(t, f, "x\n")
	}
	g.pour(t, "2.5.24_2")
	return g
}

func (g gpgMac) write(t *testing.T, name, text string) {
	if err := os.WriteFile(filepath.Join(g.dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// pour links gpg-agent to the version's own directory, as mise does at each pour of the formula.
func (g gpgMac) pour(t *testing.T, version string) {
	link := g.dir + "/brew/bin/gpg-agent"
	_ = os.Remove(link)
	if err := os.Symlink("../Cellar/gnupg/"+version+"/bin/gpg-agent", link); err != nil {
		t.Fatal(err)
	}
}

// here is argv with the Mac's paths under the directory.
func (g gpgMac) here(argv []string) []string {
	paths := strings.NewReplacer("/opt/homebrew", g.dir+"/brew", "/etc/ws", g.dir+"/root", "/Users/v/.gnupg", g.dir+"/gnupg")
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = paths.Replace(a)
	}
	return out
}

func (g gpgMac) passes(argv []string, env ...string) bool {
	argv = g.here(argv)
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // the role's own line
	cmd.Env = append(slices.Clone(g.env), env...)
	return cmd.Run() == nil
}

// A new agent starts on the first run, and where a file or gnupg differs from the last start's. A
// run that changes neither leaves the agent, and with it the card's PIN.
func TestGpgAgentStartsAgainWhereItsConfigOrGnupgDiffers(t *testing.T) {
	t.Parallel()
	command, check := stateRun(t, "gpg-agent")
	g := newGpgMac(t)
	for _, c := range []struct {
		name   string
		change func()
	}{
		{"the first run", func() {}},
		{"another gpg-agent.conf", func() { g.write(t, "gnupg/gpg-agent.conf", "y\n") }},
		{"another scdaemon.conf", func() { g.write(t, "gnupg/scdaemon.conf", "y\n") }},
		{"another script", func() { g.write(t, "root/scdaemon", "y\n") }},
		{"another gnupg", func() { g.pour(t, "2.5.25") }},
	} {
		c.change()
		if g.passes(check) {
			t.Errorf("%s: the check passes, so the agent goes on with the last start's", c.name)
		}
		if g.passes(command, "FAIL=--launch") || g.passes(check) {
			t.Errorf("%s: a start that failed passes", c.name)
		}
		_ = os.Remove(g.dir + "/log")
		if !g.passes(command) || !g.passes(check) {
			t.Errorf("%s: the command or the check after it fails", c.name)
		}
		log, err := os.ReadFile(g.dir + "/log")
		if want := "--kill scdaemon\n--kill gpg-agent\n--launch gpg-agent\n"; err != nil || string(log) != want {
			t.Errorf("%s: gpgconf ran %q, %v; want %q", c.name, log, err, want)
		}
	}
}

// The script runs gnupg's scdaemon with gpg-agent's arguments, in English whatever the user's
// language.
func TestScdaemonRunsInEnglish(t *testing.T) {
	t.Parallel()
	g := newGpgMac(t)
	effecttest.WriteProgram(t, g.dir+"/brew/libexec/scdaemon", "#!/bin/sh\necho \"$LC_ALL $*\"\n")
	text, err := os.ReadFile("files/scdaemon")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-s", "--", "--multi-server", "--homedir", "a b")
	cmd.Stdin = strings.NewReader(g.here([]string{string(text)})[0])
	cmd.Env = append(slices.Clone(g.env), "LC_ALL=de_DE.UTF-8")
	out, err := cmd.Output()
	if want := "C --multi-server --homedir a b\n"; err != nil || string(out) != want {
		t.Errorf("scdaemon got %q, %v; want %q", out, err, want)
	}
}

// The agent starts again once its three files are in place, which a first run writes after launchd
// has started it. A config of the user's own stays beside ws's.
func TestGpgAgentStartsUnderWsConfig(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	statesRun(t, m)
	conf := "/Users/v/.gnupg/gpg-agent.conf"
	m.Dirs["/Users/v/.gnupg"], m.Owners["/Users/v/.gnupg"] = 0o700, [2]int{501, 20}
	m.Files[conf], m.Owners[conf] = []byte("mine\n"), [2]int{501, 20}
	units := macUnits(t, m)
	if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	names := kind.Names(units)
	start := slices.Index(names, "state/gpg-agent")
	for _, name := range []string{"file/gpg-scdaemon", "file/gpg-agent-conf", "file/gpg-scdaemon-conf"} {
		if i := slices.Index(names, name); i < 0 || start < i {
			t.Errorf("units run in the order %q, want %s before state/gpg-agent", names, name)
		}
	}
	if slices.Index(names, "file/gpg-agent-conf") < slices.Index(names, "state/pinward") {
		t.Errorf("units run in the order %q, want state/pinward before the config that names its copy", names)
	}
	if m.Owners[conf] != [2]int{501, 20} {
		t.Errorf("gpg-agent.conf has the owner %v, want the user", m.Owners[conf])
	}
	for _, line := range []string{"pinentry-program /usr/local/bin/pinward", "scdaemon-program /etc/ws/scdaemon"} {
		if got := string(m.Files[conf]); !strings.Contains(got, "\n"+line+"\n") {
			t.Errorf("gpg-agent.conf = %q, want the line %q", got, line)
		}
	}
	if m.Modes["/etc/ws/scdaemon"] != 0o755 {
		t.Errorf("/etc/ws/scdaemon has the mode %o, want 755", m.Modes["/etc/ws/scdaemon"])
	}
	kept := false
	for path, text := range m.Files {
		kept = kept || strings.HasPrefix(path, conf+".") && string(text) == "mine\n"
	}
	if !kept {
		t.Error("the user's own gpg-agent.conf is gone")
	}
}
