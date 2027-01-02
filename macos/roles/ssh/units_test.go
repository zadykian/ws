package ssh_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/rolestest"
)

// userPath is the PATH that a run state's command of the user's runs with.
const userPath = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "

// unitsConfig is the text that the facts give /etc/ws/ssh_config.
const unitsConfig = "# Written by github.com/zadykian/ws\nHost srv\n"

// cards are the two cards' keys that the facts take from WS_KEYS.
var cards = loginkeys.List{{Name: "nano", Line: "ssh-ed25519 AAAAnano", Card: true}, {Name: "spare", Line: "ssh-ed25519 AAAAspare", Card: true}}

// macUnits loads the role's units on a Mac of the user v, whose ws is /ws.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit { return unitsBy(t, m, m) }

// unitsBy is macUnits whose units act by, a machine over m.
func unitsBy(t *testing.T, m *effecttest.Machine, by effect.Machine) []kind.Unit {
	m.Dirs["/Users/v"], m.Dirs["/etc"] = 0o750, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	units, _ := rolestest.UnitsBy(t, m, by,
		facts.Mac{User: "v", Home: "/Users/v", Cards: cards, SSH: facts.SSH{Config: unitsConfig}},
		rolestest.Specs(t, "ssh/units.toml.tmpl", "ssh/files/ssh_config.tmpl"))
	return units
}

// TestSSHConfigFollowsTheCardsAndTheSockets: ssh's text names the cards' .pubs and ~/.ssh/ws, with no
// which each login fails. So the file goes in once their units have run, in the ~/.ssh of the first.
func TestSSHConfigFollowsTheCardsAndTheSockets(t *testing.T) {
	t.Parallel()
	var names []string
	for _, u := range macUnits(t, effecttest.NewMachine()) {
		names = append(names, u.Name)
	}
	last := -1
	for _, want := range []string{"state/ssh-dir", "state/ssh-sockets", "state/ssh-cards", "file/ssh-config"} {
		at := slices.Index(names, want)
		if at <= last {
			t.Errorf("units run in the order %q, want %s after the ones before it", names, want)
		}
		last = at
	}
}

// TestSSHDirLosesOthersWriteBits: another user who may write to ~/.ssh, as on a hosted runner, could
// replace ssh's config there. So the unit mends one in place, as the user.
func TestSSHDirLosesOthersWriteBits(t *testing.T) {
	t.Parallel()
	const runs = userPath + "sh -c "
	check := runs + "[ -d \"$1\" ] && [ $((0$(stat -f %Lp \"$1\") & 022)) = 0 ] sh /Users/v/.ssh"
	mend := runs + "mkdir -p -m 700 \"$1\" && chmod go-w \"$1\" sh /Users/v/.ssh"
	m := effecttest.NewMachine()
	m.Results[check] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results[mend] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{mend: {check: {}}}
	u := rolestest.Unit(t, macUnits(t, m), "state/ssh-dir")
	if got := rolestest.Changes(t, u); len(got) == 0 {
		t.Fatal("the plan is empty, want a run, as the check fails")
	}
	rolestest.Apply(t, u)
	if !slices.Contains(m.Calls, "run "+mend) || slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
		t.Errorf("calls = %q, want the mkdir and chmod as the user alone", m.Calls)
	}
	if got := rolestest.Changes(t, u); len(got) > 0 {
		t.Errorf("second plan = %q, want none", got)
	}
}

func TestSSHIncludeRefusesAnIncludeBelow(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/Users/v/.ssh/config"] = []byte("Host *\n    User me\nInclude /etc/ws/ssh_config\n")
	m.Results[rolestest.Self+" macos ssh included"] = effecttest.Result{Err: exited("echo line 3 below >&2; exit 2")}
	u := rolestest.Unit(t, macUnits(t, m), "file/ssh-include")
	if _, err := u.Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "line 3 below") {
		t.Errorf("plan = %v, want has's refusal", err)
	}
}

// A dotfiles manager's link at ~/.ssh/config whose file holds the Include is in sync: the user
// reads through it. The fake's file at the path stands for what that read gives.
func TestSSHIncludeTakesALinkThatHoldsIt(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Links["/Users/v/.ssh/config"] = "/Users/v/dots/ssh_config"
	m.Files["/Users/v/.ssh/config"] = []byte("Include /etc/ws/ssh_config\n")
	m.Results[rolestest.Self+" macos ssh included"] = effecttest.Result{}
	if got := rolestest.Changes(t, rolestest.Unit(t, macUnits(t, m), "file/ssh-include")); len(got) > 0 {
		t.Errorf("plan = %q, want none", got)
	}
}

// exited is the error of a shell that runs script, with its exit status and standard error.
func exited(script string) error {
	_, err := exec.Command("sh", "-c", script).Output() //nolint:gosec // the test's own script
	return err
}
