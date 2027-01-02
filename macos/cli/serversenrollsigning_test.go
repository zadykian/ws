package cli

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

const (
	deleteKey = secrets.GH + " api -X DELETE user/ssh_signing_keys/"
	oldSign   = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYOld"
	// oldByHand are the lines of the two old keys that oldKeys lists.
	oldByHand = "By hand: delete the signing key main@lab at https://github.com/settings/keys\n" +
		"By hand: delete the signing key gone@lab at https://github.com/settings/keys\n"
)

// oldKeys is signingGuests, where GitHub holds an old key of main, which runs, and one of gone, which
// lab has no more. It holds keys of a-lab and of the maintainer too. gh's login may delete each.
func oldKeys(mac *secretstest.Mac) {
	signingGuests(mac)
	mac.Results[signingList] = effecttest.Result{Out: []byte("3\tmain@lab\t" + oldSign + "\n4\tmain@lab\t" + mainSign +
		"\n5\tgone@lab\t" + oldSign + "2\n6\tmain@a-lab\t" + oldSign + "3\n7\tlab\t" + oldSign + "4\n")}
	mac.Results[scopesLine] = scopes("workflow, admin:ssh_signing_key")
	for _, id := range []string{"3", "4", "5", "6", "7"} {
		mac.Results[deleteKey+id] = effecttest.Result{}
	}
}

func deletedKeys(mac *secretstest.Mac) (ids []string) {
	for _, call := range mac.Calls {
		if id, ok := strings.CutPrefix(call, "run "+deleteKey); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// One question names both old keys and the cost of a yes, which deletes them once GitHub holds dev's
// new key and the Mac's bootstrap ended.
func TestEnrollDeletesTheOldSigningKeysOnYes(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	oldKeys(mac)
	status, stdout, stderr := enrollWs(p, "yes\n")
	if status != 0 || !slices.Equal(deletedKeys(mac), []string{"3", "5"}) || strings.Count(stderr, "(yes/no)") != 1 {
		t.Fatalf("status = %d, stderr = %q, deleted %q; want the keys 3 and 5 after one question", status, stderr, deletedKeys(mac))
	}
	inOrder(t, stderr, "    - main@lab\n    - gone@lab\n", "push the commits of each guest and its forks first")
	if strings.Contains(stdout, "By hand") {
		t.Errorf("stdout = %q, want no line by hand", stdout)
	}
	added, booted, dropped := callAt(mac.Calls, devPost), callAt(mac.Calls, macBootstrapCall), callAt(mac.Calls, deleteKey)
	if added < 0 || booted < added || dropped < booted {
		t.Errorf("the add, the bootstrap and the delete come at %d, %d and %d, want that order", added, booted, dropped)
	}
}

// A no, a run with no terminal and a login without the scope each end in the lines to delete the
// keys by hand, and change no exit.
func TestEnrollPrintsTheOldSigningKeysItKeeps(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, c := range []struct {
		name, stdin string
		terminal    bool
		scopes      string
		why         string
		asked       bool
	}{
		{"a no", "no\n", true, "admin:ssh_signing_key", "the old signing keys of lab got no yes, so GitHub keeps them\n", true},
		{"no terminal", "yes\n", false, "admin:ssh_signing_key", "no terminal to ask on about the old signing keys of lab", false},
		{"no scope", "yes\n", true, "write:ssh_signing_key", "gh's login lacks admin:ssh_signing_key", false},
	} {
		p, mac, _, _ := enrollFixture(t)
		oldKeys(mac)
		p.Console = &clitest.Console{Terminal: c.terminal}
		mac.Results[scopesLine] = scopes(c.scopes)
		status, stdout, stderr := enrollWs(p, c.stdin)
		if status != 0 || len(deletedKeys(mac)) > 0 || strings.Contains(stderr, "(yes/no)") != c.asked {
			t.Errorf("%s: status = %d, stderr = %q, deleted %q; want 0 and every key kept", c.name, status, stderr, deletedKeys(mac))
		}
		inOrder(t, stdout, c.why, "push the commits of each guest and its forks before you delete", oldByHand, "ssh host.lab ")
	}
}

// A guest whose key enroll cannot read, or cannot add, may look old: so no delete follows. cat exits 1
// at a file that it cannot read, and ssh 255 at a lost link.
func TestEnrollKeepsTheSigningKeysAfterAFailure(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	catMain := "ssh host.lab cat " + guestDirs + "main/sign.pub"
	for _, c := range []struct {
		line string
		exit effecttest.ExitError
	}{{guestsLine, 1}, {guestsLine, 255}, {catMain, 1}, {catMain, 255}, {devPost, 1}} {
		p, mac, _, _ := enrollFixture(t)
		oldKeys(mac)
		mac.Results[c.line] = effecttest.Result{Err: c.exit}
		status, _, stderr := enrollWs(p, "yes\n")
		if status != 1 || len(deletedKeys(mac)) > 0 || strings.Contains(stderr, "(yes/no)") {
			t.Errorf("%q gives %v: status = %d, stderr = %q, deleted %q; want 1 and no question", c.line, c.exit, status, stderr, deletedKeys(mac))
		}
	}
}

func TestEnrollFailsWhereADeleteFails(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	oldKeys(mac)
	mac.Results[deleteKey+"3"] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, _, stderr := enrollWs(p, "yes\n")
	if want := "cannot delete the signing key main@lab by gh: exit status 1: enroll again"; status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
}

// A Ctrl-C at the bootstrap's sudo ends enroll's context. Nothing is asked then, and each old key is
// named all the same.
func TestOldSigningKeysAreNamedAfterACtrlC(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	oldKeys(mac)
	p.Machine = ending{mac}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stdout, stderr bytes.Buffer
	c := &cobra.Command{}
	c.SetContext(ctx)
	c.SetIn(strings.NewReader("yes\n"))
	c.SetOut(&stdout)
	c.SetErr(&stderr)
	lines, err := dropOldSigningKeys(c, p, "lab", map[string]string{"main": mainSign})
	if err != nil || stderr.Len() > 0 || len(deletedKeys(mac)) > 0 || !strings.HasSuffix(strings.Join(lines, "\n")+"\n", oldByHand) {
		t.Errorf("lines %q, error %v, stderr %q, deleted %q; want both keys by hand and no question", lines, err, &stderr, deletedKeys(mac))
	}
}
