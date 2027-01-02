package secrets_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The caller's key, identity, profile and config of fnox's take no part: the task's own config directory,
// under its temporary one, is empty.
func TestTaskClonesAndRunsTheBootstrapUnderFnox(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FNOX_AGE_KEY"] = "AGE-SECRET-KEY-OF-THE-CALLER"
	f.env["FNOX_AGE_IDENTITY"] = filepath.Join(f.root, "identity")
	f.env["FNOX_PROFILE"] = "ws-a"
	f.env["FNOX_CONFIG_DIR"] = filepath.Join(f.root, "home")
	if err := os.WriteFile(filepath.Join(f.root, "home/config.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := f.run(); code != 0 {
		t.Fatalf("the task exits %d, want 0:\n%s", code, out)
	}
	f.cloned()
	bootstrap := "-C " + f.side + " -E ws,secrets bootstrap"
	fnox := f.log("fnox")
	for _, want := range []string{
		"cwd=" + f.clone(),
		"argv=--if-missing error exec --only WS_A,WS_B -- true",
		"argv=--if-missing error exec --only WS_A,WS_B -- env -C " + f.side + " mise " + bootstrap,
		"key=" + f.prefix + hostKeep + "/tmp.",
		"age_key=\n", "age_identity=\n", "profile=\n", "config=\n", "daemon=off",
	} {
		if !strings.Contains(fnox, want) {
			t.Errorf("fnox's log lacks %q:\n%s", want, fnox)
		}
	}
	own := regexp.MustCompile(`(?m)^config_dir=` + regexp.QuoteMeta(filepath.Join(f.root, "tmp")) + `/[^/]+/fnox$`)
	if n := len(own.FindAllString(fnox, -1)); n != 5 {
		t.Errorf("fnox ran %d times in the task's own config directory, want 5:\n%s", n, fnox)
	}
	if got := f.log("mise"); got != bootstrap+"\n" {
		t.Errorf("mise ran %q, want %q", got, bootstrap)
	}
}

func TestTaskPassesTheBootstrapsArgumentsAndStatus(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_STATUS"] = "2"
	if code, out := f.run("plan", "--detailed-exitcode"); code != 2 {
		t.Fatalf("the task exits %d, want the bootstrap's 2:\n%s", code, out)
	}
	if got := f.log("mise"); !strings.HasSuffix(got, "bootstrap plan --detailed-exitcode\n") {
		t.Errorf("mise ran %q, want the task's arguments last", got)
	}
}

func TestTaskFastForwardsTheClone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if code, out := f.run(); code != 0 {
		t.Fatalf("the first run exits %d:\n%s", code, out)
	}
	f.push("root = true\nif_missing = \"error\"\n")
	if code, out := f.run(); code != 0 {
		t.Fatalf("the second run exits %d:\n%s", code, out)
	}
	f.cloned()
}

func TestTaskRefusesAUserButRoot(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_UID"] = "1000"
	code, out := f.run()
	f.refused(code, out, runLine)
	if _, err := os.Lstat(f.clone()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused user made the clone: %v", err)
	}
	if got := f.log("fnox"); got != "" {
		t.Errorf("fnox ran for a refused user:\n%s", got)
	}
}

// mise settings get locked prints false where MISE_LOCKED=0 or a tree without the setting says so.
func TestTaskRefusesARunWhereMisesLockedSettingIsNotTrue(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{"false", ""} {
		f := newFixture(t)
		f.env["FAKE_LOCKED"] = answer
		code, out := f.run()
		f.refused(code, out, "unset MISE_LOCKED")
		if _, err := os.Lstat(f.clone()); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a run with locked %q made the clone: %v", answer, err)
		}
	}
}

// ssh takes the deploy key from its file in the tmpfs, root's alone, and asks no agent.
func TestTaskNamesEnrollWhereGitHubRefusesTheKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["WS_SECRETS_REPO"] = "git@github.com:o/r.git"
	code, out := f.run()
	f.refused(code, out, enrollHint)
	pin, err := filepath.EvalSymlinks(filepath.Join(f.root, "roles/secrets/github_known_hosts"))
	if err != nil {
		t.Fatal(err)
	}
	ssh := f.log("ssh")
	for _, want := range []string{
		"-F /dev/null -i " + f.prefix + hostKeep + "/tmp.",
		"-o IdentitiesOnly=yes", "-o IdentityAgent=none", "-o BatchMode=yes",
		"-o UserKnownHostsFile=" + pin,
		"-o GlobalKnownHostsFile=/dev/null", "-o StrictHostKeyChecking=yes", "-o UpdateHostKeys=no",
		"-o ConnectTimeout=20",
	} {
		if !strings.Contains(ssh, want) {
			t.Errorf("ssh's arguments lack %q:\n%s", want, ssh)
		}
	}
	if got, want := f.log("ssh-key"), "600 THE-FAKE-DEPLOY-KEY\n"; got != want {
		t.Errorf("ssh's key has the mode and the text %q, want %q", got, want)
	}
	f.keepsNoKey()
}

func TestTaskNamesTheKeysResetWhereTheDeployKeyDoesNotOpen(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_DEPLOY"] = "1"
	code, out := f.run()
	f.refused(code, out, "the deploy key "+f.prefix+hostSeal+" does not open: see ubuntu/runbook.md#the-keys-reset")
	if _, err := os.Lstat(f.clone()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the task fetched with no deploy key: %v", err)
	}
	f.keepsNoKey()
}

// The values open by the fleet key alone, which enroll sends anew.
func TestTaskNamesEnrollWhereTheFleetKeyDoesNotOpen(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_OPEN"] = "1"
	code, out := f.run()
	f.refused(code, out, "the fleet key "+f.prefix+hostFleet+" does not open: on the Mac, run ws macos servers enroll")
	f.refused(code, out, enrollHint)
	// A fleet key that a rotation replaced still opens, but no value of the secrets.
	f = newFixture(t)
	f.env["FAKE_DECRYPT"] = "1"
	code, out = f.run()
	f.refused(code, out, "the fleet key opens no shared value of the secrets: on the Mac, run ws macos servers enroll")
	f.refused(code, out, enrollHint)
}
