package ssh_test

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/macos/facts"
)

// userPath is the PATH that a run state's command of the user's runs with.
const userPath = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "

// unitsConfig is the text that the facts give /etc/ws/ssh_config.
const unitsConfig = "# Written by github.com/zadykian/ws\nHost srv\n"

// misesSeward is where mise installs the tree's seward.
const misesSeward = "/Users/v/.local/share/mise/installs/github-zadykian-seward/VERSION/seward"

// cards are the two cards' keys that the facts take from WS_KEYS.
var cards = loginkeys.List{{Name: "nano", Line: "ssh-ed25519 AAAAnano", Card: true}, {Name: "spare", Line: "ssh-ed25519 AAAAspare", Card: true}}

// macUnits loads the role's units on a Mac of the user v, whose ws is /ws.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit { return unitsOn(t, m, false) }

// unitsOn is macUnits on a virtual machine where vm is set.
func unitsOn(t *testing.T, m *effecttest.Machine, vm bool) []kind.Unit { return unitsBy(t, m, m, vm) }

// unitsBy is unitsOn whose units act by, a machine over m.
func unitsBy(t *testing.T, m *effecttest.Machine, by effect.Machine, vm bool) []kind.Unit {
	fsys := fstest.MapFS{}
	for _, name := range []string{"units.toml.tmpl", "files/ssh_config.tmpl"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["ssh/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"], m.Dirs["/etc"] = 0o750, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	units, err := kind.Load(kind.Env{M: by, Out: &effecttest.Out{}, Self: "/ws", System: kind.MacOS, User: "v",
		Data: facts.Mac{User: "v", Home: "/Users/v", VM: vm, Cards: cards, SSH: facts.SSH{Config: unitsConfig, SewardFrom: misesSeward}}}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

func TestSSHUnitsWriteTheHostsAndTheInclude(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["ssh -G -F /etc/ws/ssh_config.ws-check localhost"] = effecttest.Result{}
	m.Results["/ws macos ssh included"] = effecttest.Result{Err: exited("exit 1")}
	m.Files["/Users/v/.ssh/config"], m.Owners["/Users/v/.ssh/config"] = []byte("Host *\n    User me\n"), [2]int{501, 20}
	m.Dirs["/Users/v/.ssh"], m.Owners["/Users/v/.ssh"] = 0o700, [2]int{501, 20}
	units := macUnits(t, m)
	// The fake's has answers alike whatever the file holds, so each unit applies once, and has
	// answers 0 after. The units of seward, the keys and ~/.ssh have tests of their own.
	for _, u := range units {
		if hasOwnTest(u.Name) {
			continue
		}
		p, err := u.Step.Plan(t.Context())
		if err == nil {
			err = u.Step.Apply(t.Context(), p)
		}
		if err != nil {
			t.Fatalf("%s: %v", u.Name, err)
		}
	}
	if got := string(m.Files["/etc/ws/ssh_config"]); got != unitsConfig {
		t.Errorf("/etc/ws/ssh_config = %q, want the facts' text", got)
	}
	want := "Include /etc/ws/ssh_config\n\nHost *\n    User me\n"
	if got := string(m.Files["/Users/v/.ssh/config"]); got != want {
		t.Errorf("~/.ssh/config = %q, want %q", got, want)
	}
	m.Results["/ws macos ssh included"] = effecttest.Result{}
	for _, u := range units {
		if hasOwnTest(u.Name) {
			continue
		}
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", u.Name, p.Changes, err)
		}
	}
}

// TestSSHKeyUnitsMakeTheKeysAsTheUser: each key's unit runs seward's keygen as the user, never
// through sudo, and with --store file on a virtual machine alone. It runs where the key or its .pub
// is missing, as keygen writes a lost .pub again, and not where both are there.
func TestSSHKeyUnitsMakeTheKeysAsTheUser(t *testing.T) {
	t.Parallel()
	const runs = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin /usr/local/bin/seward keygen "
	for _, vm := range []bool{false, true} {
		store := ""
		if vm {
			store = " --store file"
		}
		for _, name := range []string{"ws-auth", "ws-sign"} {
			key := "/Users/v/.ssh/" + name
			for _, have := range [][]string{nil, {key}, {key + ".pub"}, {key, key + ".pub"}} {
				m := effecttest.NewMachine()
				m.Results[runs+name+store] = effecttest.Result{}
				for _, f := range have {
					m.Files[f] = []byte("x")
				}
				u := unitNamed(t, unitsOn(t, m, vm), "state/ssh-"+strings.TrimPrefix(name, "ws-")+"-key")
				p, err := u.Step.Plan(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				if want := len(have) < 2; (len(p.Changes) > 0) != want {
					t.Errorf("%s, vm %v, files %q: changes = %v, want a run: %v", name, vm, have, p.Changes, want)
				}
				if len(p.Changes) == 0 {
					continue
				}
				if err := u.Step.Apply(t.Context(), p); err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(m.Calls, "run "+runs+name+store) || slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
					t.Errorf("%s, vm %v: calls = %q, want keygen as the user alone, with a store where vm", name, vm, m.Calls)
				}
			}
		}
	}
}

// TestSSHConfigFollowsTheCards: ssh's text names the cards' .pubs, so the file goes in once the unit
// that writes them has run, in the ~/.ssh of the unit before.
func TestSSHConfigFollowsTheCards(t *testing.T) {
	t.Parallel()
	var names []string
	for _, u := range macUnits(t, effecttest.NewMachine()) {
		names = append(names, u.Name)
	}
	dir, pubs, config := slices.Index(names, "state/ssh-dir"), slices.Index(names, "state/ssh-cards"), slices.Index(names, "file/ssh-config")
	if dir < 0 || pubs < dir || config < pubs {
		t.Errorf("units run in the order %q, want state/ssh-dir, state/ssh-cards, then file/ssh-config", names)
	}
}

// TestSSHDirLosesOthersWriteBitsBeforeTheKeys: seward makes no key in a ~/.ssh that another user
// may write to, as a hosted runner's is. So the unit mends one in place, as the user, after
// seward's copy and before each key's unit.
func TestSSHDirLosesOthersWriteBitsBeforeTheKeys(t *testing.T) {
	t.Parallel()
	const runs = userPath + "sh -c "
	check := runs + "[ -d \"$1\" ] && [ $((0$(stat -f %Lp \"$1\") & 022)) = 0 ] sh /Users/v/.ssh"
	mend := runs + "mkdir -p -m 700 \"$1\" && chmod go-w \"$1\" sh /Users/v/.ssh"
	m := effecttest.NewMachine()
	m.Results[check] = effecttest.Result{Err: exited("exit 1")}
	m.Results[mend] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{mend: {check: {}}}
	units := macUnits(t, m)
	var names []string
	for _, u := range units {
		names = append(names, u.Name)
	}
	at := slices.Index(names, "state/ssh-dir")
	for _, key := range []string{"state/ssh-auth-key", "state/ssh-sign-key"} {
		if slices.Index(names, "state/seward") > at || slices.Index(names, key) < at {
			t.Errorf("units run in the order %q, want state/seward, state/ssh-dir, then %s", names, key)
		}
	}
	u := unitNamed(t, units, "state/ssh-dir")
	p, err := u.Step.Plan(t.Context())
	if err != nil || len(p.Changes) == 0 {
		t.Fatalf("plan = %v, %v; want a run, as the check fails", p.Changes, err)
	}
	if err := u.Step.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "run "+mend) || slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
		t.Errorf("calls = %q, want the mkdir and chmod as the user alone", m.Calls)
	}
	if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
		t.Errorf("second plan = %v, %v; want none", p.Changes, err)
	}
}

// hasOwnTest is true of the units that seward's tests plan and apply on their own.
func hasOwnTest(name string) bool {
	return slices.Contains([]string{"state/seward", "state/ssh-auth-key", "state/ssh-cards", "state/ssh-dir", "state/ssh-sign-key"}, name)
}

func unitNamed(t *testing.T, units []kind.Unit, name string) kind.Unit {
	for _, u := range units {
		if u.Name == name {
			return u
		}
	}
	t.Fatalf("the role has no %s", name)
	return kind.Unit{}
}

func TestSSHIncludeRefusesAnIncludeBelow(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/Users/v/.ssh/config"] = []byte("Host *\n    User me\nInclude /etc/ws/ssh_config\n")
	m.Results["/ws macos ssh included"] = effecttest.Result{Err: exited("echo line 3 below >&2; exit 2")}
	for _, u := range macUnits(t, m) {
		if u.Name != "file/ssh-include" {
			continue
		}
		if _, err := u.Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "line 3 below") {
			t.Errorf("plan = %v, want has's refusal", err)
		}
	}
}

// A dotfiles manager's link at ~/.ssh/config whose file holds the Include is in sync: the user
// reads through it. The fake's file at the path stands for what that read gives.
func TestSSHIncludeTakesALinkThatHoldsIt(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Links["/Users/v/.ssh/config"] = "/Users/v/dots/ssh_config"
	m.Files["/Users/v/.ssh/config"] = []byte("Include /etc/ws/ssh_config\n")
	m.Results["/ws macos ssh included"] = effecttest.Result{}
	for _, u := range macUnits(t, m) {
		if u.Name != "file/ssh-include" {
			continue
		}
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("plan = %v, %v; want none", p.Changes, err)
		}
	}
}

// exited is the error of a shell that runs script, with its exit status and standard error.
func exited(script string) error {
	_, err := exec.Command("sh", "-c", script).Output() //nolint:gosec // the test's own script
	return err
}
