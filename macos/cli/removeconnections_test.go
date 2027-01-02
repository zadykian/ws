package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// exitsOf are the commands of calls that end a connection.
func exitsOf(calls []string) []string {
	return slices.DeleteFunc(slices.Clone(calls), func(c string) bool { return !strings.HasPrefix(c, "run ssh -O exit ") })
}

// The connections of lab's host, its default guests and each guest in known_hosts end before the
// first line and file of lab's goes. A file that is missing or a link leaves the names it can.
func TestRemoveEndsTheConnectionsOfTheServer(t *testing.T) {
	t.Parallel()
	byName := []string{"run ssh -O exit host.lab", "run ssh -O exit main.lab", "run ssh -O exit review.lab"}
	for _, c := range []struct {
		name, text, link string
		more             []string
	}{
		{"the host's line alone", "host.srv ssh-ed25519 AAAA\nhost.lab ssh-ed25519 BBBB\n", "", nil},
		{"guests, one at a port", "db.srv ssh-ed25519 AAAA\nbox.lab ssh-ed25519 BBBB\n[old.lab]:2222 ssh-ed25519 CCCC\n", "",
			[]string{"run ssh -O exit box.lab", "run ssh -O exit -p 2222 old.lab"}},
		{"a link", "box.lab ssh-ed25519 BBBB\n", "/d/known_hosts", []string{"run ssh -O exit box.lab"}},
		{"no file", "", "", nil},
	} {
		want := slices.Concat(byName, c.more)
		for _, ends := range []bool{true, false} {
			p, m := removeFixture()
			m.Results[bootstrapLine] = effecttest.Result{}
			m.Files[knownHosts] = []byte(c.text)
			if c.text == "" {
				delete(m.Files, knownHosts)
			}
			if c.link != "" {
				m.Links[knownHosts] = c.link
			}
			for _, known := range []string{"box.lab", "[old.lab]:2222"} {
				m.Results[findLine(known)] = effecttest.Result{Out: []byte("# Host " + known + " found: line 2\n")}
				m.Results[dropLine(known)] = effecttest.Result{}
			}
			for _, line := range want {
				res := effecttest.Result{}
				if !ends {
					res.Err = effecttest.ExitError(255)
				}
				m.Results[strings.TrimPrefix(line, "run ")] = res
			}
			status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
			if status != 0 || stderr != "" || !strings.HasPrefix(stdout, "removed lab\n") {
				t.Errorf("%s, exits that pass %t: status = %d, stdout = %q, stderr = %q; want 0 and removed lab", c.name, ends,
					status, stdout, stderr)
			}
			if got := exitsOf(m.Calls); !slices.Equal(got, want) {
				t.Errorf("%s: remove ran %q, want %q", c.name, got, want)
			}
			last := callAt(m.Calls, want[len(want)-1])
			for _, part := range []string{"run ssh-keygen -R ", "rm -rf /etc/ws/servers/lab"} {
				if at := callAt(m.Calls, part); at >= 0 && at < last {
					t.Errorf("%s: %q comes at %d, before the last exit at %d", c.name, part, at, last)
				}
			}
		}
	}
}

// A removal that the secrets stop keeps the server, and with it each session open there.
func TestRemoveThatTheSecretsStopEndsNoConnection(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for name, c := range map[string]struct {
		line string
		res  effecttest.Result
	}{
		"a repository out of reach": {secrets.GH + " api repos/o/n --jq .private", effecttest.Result{Err: errors.New("exit status 1")}},
		"a failed check": {secrets.GH + " pr checks " + secretstest.Pull + " --json name,bucket",
			effecttest.Result{Out: []byte(`[{"name":"values","bucket":"fail"}]`)}},
	} {
		p, mac, _ := removeSecretsFixture(t, nil)
		mac.Results[c.line] = c.res
		if status, _, stderr := runWs(p, "macos", "servers", "remove", "lab"); status != 1 {
			t.Errorf("%s: status = %d, stderr = %q; want 1", name, status, stderr)
		}
		if got := exitsOf(mac.Calls); len(got) > 0 {
			t.Errorf("%s: remove ran %q, want no connection ended", name, got)
		}
	}
}

// The connections end once the last change of the secrets is made.
func TestRemoveEndsTheConnectionsAfterTheSecrets(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, nil)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "lab", Key: labDeploy, ReadOnly: true}}
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 0 {
		t.Fatalf("remove lab: status = %d, stderr = %q", status, stderr)
	}
	deleted, ended := callAt(mac.Calls, " -X DELETE repos/o/n/keys/5"), callAt(mac.Calls, "run ssh -O exit ")
	if deleted < 0 || ended < deleted {
		t.Errorf("the first exit comes at %d and the deploy key's deletion at %d, want the deletion first: %q", ended, deleted, mac.Calls)
	}
}
