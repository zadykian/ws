package ssh_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// copySeward is the shell line of seward's copy: a mark, the copy, and a restart of the agent that
// launchd has loaded. The mark goes once the restart is done.
const copySeward = "test -x \"$1\" && mkdir -p /usr/local/bin && touch /usr/local/bin/.seward.restart && " +
	"install -o root -g wheel -m 0755 \"$1\" /usr/local/bin/.seward.new && " +
	"mv -f /usr/local/bin/.seward.new /usr/local/bin/seward && agent=gui/$(id -u \"$2\")/dev.mise.seward && " +
	"if launchctl print \"$agent\" >/dev/null 2>&1; then launchctl kickstart -k \"$agent\"; fi && " +
	"rm -f /usr/local/bin/.seward.restart"

// checkSeward is the shell line of seward's check, which a mark left by a failed restart fails.
const checkSeward = "[ ! -e /usr/local/bin/.seward.restart ] && cmp -s \"$1\" /usr/local/bin/seward && " +
	"[ \"$(stat -f %u:%g:%Lp /usr/local/bin/seward)\" = 0:0:755 ]"

func TestSSHUnitCopiesSewardAsRoot(t *testing.T) {
	const runs = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin sh -c "
	check := runs + checkSeward + " sh " + misesSeward
	cp := runs + copySeward + " sh " + misesSeward + " v"
	m := effecttest.NewMachine()
	m.Results[check] = effecttest.Result{Err: exited("exit 1")}
	m.Results[cp] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{cp: {check: {}}}
	for _, u := range macUnits(t, m) {
		if u.Name != "state/seward" {
			continue
		}
		p, err := u.Step.Plan(t.Context())
		if err != nil || len(p.Changes) == 0 {
			t.Fatalf("plan = %v, %v; want the copy, as the check fails", p.Changes, err)
		}
		if err := u.Step.Apply(t.Context(), p); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(m.Calls, "run "+check) || !slices.Contains(m.Calls, "root "+cp) {
			t.Errorf("calls = %q, want the check as the user and the copy through sudo", m.Calls)
		}
		m.Calls = nil
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("second plan = %v, %v; want none", p.Changes, err)
		}
		if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
			t.Errorf("the second plan ran %q, want no copy", m.Calls)
		}
		return
	}
	t.Error("the role has no state/seward")
}

// TestSewardsCopyRestartsALoadedAgent runs the copy's line, its directory a temporary one, with
// stand-ins for install, id, launchctl and stat, then the check's. A copy restarts the agent where
// launchd has it loaded, and leaves it to mise where not. A failed restart fails the unit, and its
// mark fails the check until a later run restarts the agent.
func TestSewardsCopyRestartsALoadedAgent(t *testing.T) {
	for _, c := range []struct {
		name      string
		marked    bool
		loaded    bool
		kickstart string
		ok        bool
		want      string
	}{
		{"loaded", false, true, "exit 0", true, "kickstart -k gui/501/dev.mise.seward\n"},
		{"not loaded", false, false, "exit 0", true, ""},
		{"a failed restart", false, true, "exit 3", false, "kickstart -k gui/501/dev.mise.seward\n"},
		{"a run after a failed restart", true, true, "exit 0", true, "kickstart -k gui/501/dev.mise.seward\n"},
	} {
		dir := t.TempDir()
		bin, dest, log := dir+"/bin", dir+"/usr/local/bin", dir+"/launchctl.log"
		if err := os.MkdirAll(dest, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(bin, 0o750); err != nil {
			t.Fatal(err)
		}
		if c.marked {
			if err := os.WriteFile(dest+"/.seward.restart", nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		standIn(t, bin, "install", `cp "$7" "$8"`)
		standIn(t, bin, "id", `[ "$*" = "-u v" ] && echo 501`)
		standIn(t, bin, "stat", `echo 0:0:755`)
		loaded := "exit 1"
		if c.loaded {
			loaded = "exit 0"
		}
		standIn(t, bin, "launchctl", `[ "$1" = print ] && `+loaded+`
echo "$*" >>`+log+`
`+c.kickstart)
		standIn(t, dir, "seward", "")
		env := []string{"PATH=" + bin + ":/usr/bin:/bin"}
		out, err := shLine(env, strings.ReplaceAll(copySeward, "/usr/local/bin", dest), dir+"/seward", "v")
		if (err == nil) != c.ok {
			t.Errorf("%s: the line = %v, %s; want success %v", c.name, err, out, c.ok)
		}
		if _, err := os.Stat(dest + "/seward"); err != nil {
			t.Errorf("%s: no copy: %v", c.name, err)
		}
		if got, _ := os.ReadFile(log); string(got) != c.want { //nolint:gosec // G304: the test's own file
			t.Errorf("%s: launchctl ran %q, want %q", c.name, got, c.want)
		}
		if out, err := shLine(env, strings.ReplaceAll(checkSeward, "/usr/local/bin", dest), dir+"/seward"); (err == nil) != c.ok {
			t.Errorf("%s: the check = %v, %s; want success %v", c.name, err, out, c.ok)
		}
	}
}

// shLine runs line by sh -c under env, with args as its $1 on, and returns its output.
func shLine(env []string, line string, args ...string) ([]byte, error) {
	cmd := exec.Command("sh", append([]string{"-c", line, "sh"}, args...)...) //nolint:gosec // G204: the role's own line
	cmd.Env = env
	return cmd.CombinedOutput()
}

// standIn writes an executable of the name into dir, whose body is a shell script.
func standIn(t *testing.T, dir, name, body string) {
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil { //nolint:gosec // G306: the test's own stand-in runs
		t.Fatal(err)
	}
}
