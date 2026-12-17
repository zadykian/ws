package git_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/internal/ghcli"
	"github.com/zadykian/ws/macos/roles/git"
)

const (
	authList = ghcli.GH + " api --paginate user/keys --jq .[] | [.id, .title, .key] | @tsv"
	signList = ghcli.GH + " api --paginate user/ssh_signing_keys --jq .[] | [.id, .title, .key] | @tsv"
	authKey  = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAuth"
	oldKey   = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYOld"
	title    = "studio ws-auth 1A2B3C4D"
	addAuth  = ghcli.GH + " api -X POST user/keys -f title=" + title + " -f key=" + authKey
	ioreg    = "ioreg -rd1 -c IOPlatformExpertDevice"
	// ioregOut is the line of ioreg's that names the Mac's hardware UUID, among others.
	ioregOut = "+-o Mac  <class IOPlatformExpertDevice>\n  {\n    \"IOPlatformSerialNumber\" = \"X\"\n" +
		"    \"IOPlatformUUID\" = \"1a2b3c4d-0000-4000-8000-000000000001\"\n  }\n"
)

// keyMac is a Mac called studio whose ws-auth.pub holds authKey, and whose account lists listed as
// its authentication keys.
func keyMac(listed string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files["/Users/v/.ssh/ws-auth.pub"] = []byte(authKey + " ws-auth\n")
	m.Results["scutil --get LocalHostName"] = effecttest.Result{Out: []byte("studio\n")}
	m.Results[ioreg] = effecttest.Result{Out: []byte(ioregOut)}
	m.Results[authList] = effecttest.Result{Out: []byte(listed)}
	m.Results[addAuth] = effecttest.Result{}
	return m
}

func authKeyOf(m *effecttest.Machine) git.Key {
	return git.Key{M: m, Kind: ghcli.Auth, Home: "/Users/v", Name: "ws-auth"}
}

// applyKey plans the key and applies its changes, and returns their headlines.
func applyKey(t *testing.T, k git.Key) []string {
	t.Helper()
	changes, err := k.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, c := range changes {
		lines = append(lines, step.Headline(c))
		if err := c.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return lines
}

// writes are the calls that change the account.
func writes(m *effecttest.Machine) []string {
	return slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !strings.Contains(c, " -X ") })
}

func TestKeyAddsWhatTheAccountLacks(t *testing.T) {
	t.Parallel()
	m := keyMac("4\tlaptop ws-auth\t" + oldKey + "\n")
	lines := applyKey(t, authKeyOf(m))
	if want := []string{"would add /Users/v/.ssh/ws-auth.pub to GitHub as the authentication key " + title}; !slices.Equal(lines, want) {
		t.Errorf("changes = %q; want %q", lines, want)
	}
	if want := []string{"run " + addAuth}; !slices.Equal(writes(m), want) {
		t.Errorf("writes = %q; want %q", writes(m), want)
	}
}

// GitHub takes a key once, so one that the runbook's steps added under another title stays.
func TestAKeyTheAccountHoldsUnderAnyTitleIsInSync(t *testing.T) {
	t.Parallel()
	m := keyMac("4\tlaptop ws-auth\t" + oldKey + "\n5\tby hand\t" + authKey + " me@studio\n")
	if lines := applyKey(t, authKeyOf(m)); len(lines) > 0 {
		t.Errorf("changes = %q; want none", lines)
	}
	if len(writes(m)) > 0 {
		t.Errorf("writes = %q; want none", writes(m))
	}
}

// A new key of seward's replaces the key of the Mac's title and its kind. A guest's key, one of
// another title, another Mac's of the same name and the signing keys stay.
func TestANewKeyReplacesTheKeyOfTheMacsTitleAlone(t *testing.T) {
	t.Parallel()
	m := keyMac("4\t" + title + "\t" + oldKey + "\n6\tmain@studio\tssh-ed25519 AAAAGuest\n" +
		"7\tstudio\tssh-ed25519 AAAAName\n8\tstudio ws-sign 1A2B3C4D\tssh-ed25519 AAAASign\n" +
		"9\tstudio ws-auth 9F8E7D6C\tssh-ed25519 AAAAOtherMac\n")
	m.Results[ghcli.GH+" api -X DELETE user/keys/4"] = effecttest.Result{}
	lines := applyKey(t, authKeyOf(m))
	if want := []string{"would replace the authentication key " + title + " on GitHub with /Users/v/.ssh/ws-auth.pub"}; !slices.Equal(lines, want) {
		t.Errorf("changes = %q; want %q", lines, want)
	}
	if want := []string{"run " + addAuth, "run " + ghcli.GH + " api -X DELETE user/keys/4"}; !slices.Equal(writes(m), want) {
		t.Errorf("writes = %q; want the add, then the delete of id 4 alone", writes(m))
	}
	if slices.Contains(m.Calls, "run "+signList) {
		t.Errorf("calls = %q; want none of the signing keys", m.Calls)
	}
}

func TestTheSigningKeyGoesToItsOwnKind(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/Users/v/.ssh/ws-sign.pub"] = []byte(authKey + " ws-sign\n")
	m.Results["scutil --get LocalHostName"] = effecttest.Result{Out: []byte("studio\n")}
	m.Results[ioreg] = effecttest.Result{Out: []byte(ioregOut)}
	m.Results[signList] = effecttest.Result{}
	add := ghcli.GH + " api -X POST user/ssh_signing_keys -f title=studio ws-sign 1A2B3C4D -f key=" + authKey
	m.Results[add] = effecttest.Result{}
	applyKey(t, git.Key{M: m, Kind: ghcli.Signing, Home: "/Users/v", Name: "ws-sign"})
	if want := []string{"run " + add}; !slices.Equal(writes(m), want) {
		t.Errorf("writes = %q; want %q", writes(m), want)
	}
}

func TestKeyRefuses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		set  func(m *effecttest.Machine)
		want string
	}{
		"no .pub":        {func(m *effecttest.Machine) { delete(m.Files, "/Users/v/.ssh/ws-auth.pub") }, "ws-auth.pub is missing"},
		"no key in .pub": {func(m *effecttest.Machine) { m.Files["/Users/v/.ssh/ws-auth.pub"] = []byte("\n") }, "ws macos ssh remove ws-auth"},
		"a name with a space": {func(m *effecttest.Machine) {
			m.Results["scutil --get LocalHostName"] = effecttest.Result{Out: []byte("my mac\n")}
		}, "not a name of letters"},
		"no hardware UUID": {func(m *effecttest.Machine) {
			m.Results[ioreg] = effecttest.Result{Out: []byte("+-o Mac  <class IOPlatformExpertDevice>\n")}
		}, "names no IOPlatformUUID"},
		"no answer from GitHub": {func(m *effecttest.Machine) {
			m.Results[authList] = effecttest.Result{Err: errors.New("exit status 1")}
		}, "once GitHub answers"},
	} {
		m := keyMac("")
		c.set(m)
		if _, err := authKeyOf(m).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: plan = %v; want %q", name, err, c.want)
		}
		if len(writes(m)) > 0 {
			t.Errorf("%s: writes = %q; want none", name, writes(m))
		}
	}
}

// The new key is on the account before the old one goes, so a failed delete leaves both, and names
// the page where a person deletes it.
func TestAFailedDeleteNamesThePage(t *testing.T) {
	t.Parallel()
	m := keyMac("4\t" + title + "\t" + oldKey + "\n")
	m.Results[ghcli.GH+" api -X DELETE user/keys/4"] = effecttest.Result{Err: errors.New("exit status 1")}
	changes, err := authKeyOf(m).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "https://github.com/settings/keys") {
		t.Errorf("apply = %v; want one that names the keys' page", err)
	}
	if got := writes(m); len(got) != 2 || got[0] != "run "+addAuth {
		t.Errorf("writes = %q; want the add first", got)
	}
}

// A delete that failed leaves the old key beside the new one, and the next run deletes it alone.
func TestTheNextRunDeletesAnOldKeyThatStayed(t *testing.T) {
	t.Parallel()
	m := keyMac("4\t" + title + "\t" + oldKey + "\n9\t" + title + "\t" + authKey + "\n")
	m.Results[ghcli.GH+" api -X DELETE user/keys/4"] = effecttest.Result{}
	lines := applyKey(t, authKeyOf(m))
	if want := []string{"would delete the old authentication key " + title + " on GitHub, which /Users/v/.ssh/ws-auth.pub replaced"}; !slices.Equal(lines, want) {
		t.Errorf("changes = %q; want %q", lines, want)
	}
	if want := []string{"run " + ghcli.GH + " api -X DELETE user/keys/4"}; !slices.Equal(writes(m), want) {
		t.Errorf("writes = %q; want the delete of id 4 alone", writes(m))
	}
}
