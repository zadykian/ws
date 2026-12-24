package secrets_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The caller's key, identity and config of fnox's take no part: the task's own config directory,
// under its temporary one, is empty.
func TestTaskClonesAndRunsTheBootstrapUnderFnox(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FNOX_AGE_KEY"] = "AGE-SECRET-KEY-OF-THE-CALLER"
	f.env["FNOX_AGE_IDENTITY"] = filepath.Join(f.root, "identity")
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
		"argv=--if-missing error exec --only WS_A -- true",
		"argv=-P ws-a --if-missing error exec --only WS_A,WS_B -- true",
		"argv=-P ws-a --if-missing error exec --only WS_A,WS_B -- env -C " + f.side + " mise " + bootstrap,
		"key=" + f.prefix + hostKeep + "/tmp.",
		"age_key=\n", "age_identity=\n", "config=\n", "daemon=off",
	} {
		if !strings.Contains(fnox, want) {
			t.Errorf("fnox's log lacks %q:\n%s", want, fnox)
		}
	}
	own := regexp.MustCompile(`(?m)^config_dir=` + regexp.QuoteMeta(filepath.Join(f.root, "tmp")) + `/[^/]+/fnox$`)
	if n := len(own.FindAllString(fnox, -1)); n != 6 {
		t.Errorf("fnox ran %d times in the task's own config directory, want 6:\n%s", n, fnox)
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
	f.push("fnox.toml", "root = true\nif_missing = \"error\"\n")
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

func TestTaskNamesEnrollWhereGitHubRefusesTheKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["WS_SECRETS_REPO"] = "git@github.com:o/r.git"
	code, out := f.run()
	f.refused(code, out, enrollHint)
	ssh := f.log("ssh")
	for _, want := range []string{
		"-F /dev/null", "-i " + f.prefix + hostDeploy,
		"-o IdentitiesOnly=yes", "-o IdentityAgent=" + f.prefix + hostAgent, "-o BatchMode=yes",
		"-o UserKnownHostsFile=" + filepath.Join(f.side, "../roles/secrets/github_known_hosts"),
		"-o GlobalKnownHostsFile=/dev/null", "-o StrictHostKeyChecking=yes", "-o UpdateHostKeys=no",
	} {
		if !strings.Contains(ssh, want) {
			t.Errorf("ssh's arguments lack %q:\n%s", want, ssh)
		}
	}
}

// A host with no profile runs the bootstrap on the shared values alone, by fnox with no -P.
func TestTaskRunsTheSharedValuesWithoutAProfile(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_HOST"] = "ws-b"
	if code, out := f.run(); code != 0 {
		t.Fatalf("the task exits %d, want 0:\n%s", code, out)
	}
	bootstrap := "-C " + f.side + " -E ws,secrets bootstrap"
	fnox := f.log("fnox")
	for _, want := range []string{"argv=--if-missing error exec --only WS_A -- true\n", "argv=--if-missing error exec --only WS_A,WS_B -- env -C " + f.side + " mise " + bootstrap + "\n"} {
		if !strings.Contains(fnox, want) {
			t.Errorf("fnox's log lacks %q:\n%s", want, fnox)
		}
	}
	if strings.Contains(fnox, "-P ") {
		t.Errorf("fnox ran under a profile:\n%s", fnox)
	}
	if got := f.log("mise"); got != bootstrap+"\n" {
		t.Errorf("mise ran %q, want %q", got, bootstrap)
	}
}

// Where a profile stands, the secrets key may be no recipient of it yet, which add mends.
func TestTaskNamesAddWhereTheSecretsKeyOpensNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_DECRYPT_PROFILE"] = "1"
	code, out := f.run()
	f.refused(code, out, "the secrets key opens no value of the profile fnox.ws-a.toml: on the Mac, run ws macos secrets add")
	f.refused(code, out, addHint)
}

// With no profile, the shared values open by the fleet key alone, which enroll sends anew.
func TestTaskNamesEnrollWhereTheFleetKeyDoesNotOpen(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_OPEN_FLEET"] = "1"
	code, out := f.run()
	f.refused(code, out, "the fleet key "+f.prefix+hostFleet+" does not open: on the Mac, run ws macos servers enroll")
	f.refused(code, out, enrollHint)
	// A fleet key that a rotation replaced still opens, but no shared value, with a profile or not.
	for _, host := range []string{"ws-a", "ws-b"} {
		f = newFixture(t)
		f.env["FAKE_HOST"], f.env["FAKE_DECRYPT"] = host, "1"
		code, out = f.run()
		f.refused(code, out, "the fleet key opens no shared value of the secrets: on the Mac, run ws macos servers enroll")
		f.refused(code, out, enrollHint)
	}
}
