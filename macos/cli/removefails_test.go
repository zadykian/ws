package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// srv took no new key, and the change is open or landed, so a later failure that keeps lab names
// srv's enroll all the same.
func TestRemoveNamesEnrollWhereALaterStepFails(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, c := range []struct {
		name, line, want string
		res              effecttest.Result
	}{
		{"a check of the pull request", secrets.GH + " pr checks " + secretstest.Pull + " --json name,bucket",
			"the check values failed", effecttest.Result{Out: []byte(`[{"name":"values","bucket":"fail"}]`)}},
		{"the deploy key's deletion", secrets.GH + " api -X DELETE repos/o/n/keys/5", "cannot delete the deploy key 5",
			effecttest.Result{Err: effecttest.ExitError(1)}},
		{"the signing key's deletion", secrets.GH + " api -X DELETE user/ssh_signing_keys/3", "cannot delete the signing key",
			effecttest.Result{Err: effecttest.ExitError(1)}},
	} {
		p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
		mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
		mac.Results[signingList] = effecttest.Result{Out: []byte("3\tmain@lab\t" + mainSign + "\n")}
		mac.Results[scopesLine] = scopes("repo, admin:ssh_signing_key")
		mac.Results[srvSealLine] = effecttest.Result{Err: effecttest.ExitError(255)}
		mac.Results[c.line] = c.res
		status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
		if status != 1 || !strings.Contains(stderr, c.want) || !strings.Contains(stderr, "lab stays on the Mac") ||
			!strings.HasSuffix(stdout, "run ws macos servers enroll --server srv\n") {
			t.Errorf("%s: status = %d, stdout = %q, stderr = %q; want %q, lab kept and srv's enroll named", c.name, status,
				stdout, stderr, c.want)
		}
	}
}

// Where no pull request opens, main keeps the key that srv holds, so an enroll of srv mends nothing.
func TestRemoveNamesNoEnrollWhereNoPullRequestOpens(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	mac.Results[srvSealLine] = effecttest.Result{Err: effecttest.ExitError(255)}
	mac.Results["git -C "+mac.Dir+" rev-parse HEAD"] = effecttest.Result{Err: effecttest.ExitError(128)}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || len(mac.Landed()) != 0 || !strings.Contains(stderr, "cannot read the commit of ") ||
		!strings.Contains(stdout, "cannot send srv the new fleet key") || strings.Contains(stdout, "servers enroll") {
		t.Errorf("status = %d, landed %+v, stdout = %q, stderr = %q; want no landing and no enroll named", status,
			mac.Landed(), stdout, stderr)
	}
}

// The guard and each refusal come before the first step that lasts: no label, key or deploy key goes,
// and no host is sent a key.
func TestRemoveRefusedLeavesNothingDone(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, c := range []struct {
		name, want string
		set        func(m *secretstest.Mac)
	}{
		{"a change that waits", "a change of the secrets waits in https://github.com/o/n/pull/9: merge it once its checks " +
			"pass, or close it: mend it, or run remove --skip-secrets", func(m *secretstest.Mac) {
			m.Results[secretstest.PullsLine] = effecttest.Result{Out: []byte("ws/remove-ws-b-20261212-101010\thttps://github.com/o/n/pull/9\n")}
		}},
		{"no admin rights of gh's", "cannot list the deploy keys of o/n", func(m *secretstest.Mac) {
			m.Results[keysLine+" --jq .[] | [.id, .title, .key, .read_only] | @tsv"] = effecttest.Result{Err: effecttest.ExitError(1)}
		}},
		{"a fleet key of another recipient", "fleet.age holds another key than the recipient fleet",
			func(m *secretstest.Mac) { m.Machine.Files[m.Dir+"/"+secrets.SharedFile] = []byte(sharedText) }},
		{"a Nano that refuses the encryption", "cannot encrypt the values of fnox.toml again",
			func(m *secretstest.Mac) { m.FnoxErr = errors.New("exit status 1") }},
	} {
		p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
		mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
		mac.Results[signingList] = effecttest.Result{Out: []byte("3\tmain@lab\t" + mainSign + "\n")}
		c.set(mac)
		status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
		if status != 1 || !strings.Contains(stderr, c.want) || !strings.Contains(stderr, "lab stays on the Mac") {
			t.Errorf("%s: status = %d, stderr = %q; want %q and lab kept", c.name, status, stderr, c.want)
		}
		for _, part := range []string{" pr create ", " -X DELETE ", srvSealLine, "rm -rf /etc/ws/servers/lab"} {
			if callAt(mac.Calls, part) >= 0 {
				t.Errorf("%s: remove ran %q: %q", c.name, part, mac.Calls)
			}
		}
	}
}
