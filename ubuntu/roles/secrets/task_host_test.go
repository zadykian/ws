package secrets_test

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The host fetches by its agent's deploy key. It opens by its secrets key and its fleet key, whose
// identities live in one file of the tmpfs for the run alone. A good run records its commit.
func TestHostTaskRunsTheBootstrapUnderTheSecretsKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if code, out := f.run(); code != 0 {
		t.Fatalf("the task exits %d, want 0:\n%s", code, out)
	}
	f.cloned()
	bootstrap := "-C " + f.side + " -E ws,secrets bootstrap"
	if got := f.log("mise"); got != bootstrap+"\n" {
		t.Errorf("mise ran %q, want %q", got, bootstrap)
	}
	want := "decrypt --name=ws-secrets-key --newline=yes " + f.prefix + hostSealed + " -\n" +
		"decrypt --name=ws-fleet-key " + f.prefix + hostFleet + " -\n"
	if got := f.log("systemd-creds"); got != want {
		t.Errorf("systemd-creds ran %q, want %q", got, want)
	}
	fnox := f.log("fnox")
	if !strings.Contains(fnox, "key="+f.prefix+hostKeep+"/tmp.") ||
		!strings.Contains(fnox, "key_text=IDENTITY-OF-THE-FAKE-SECRETS-KEY\nIDENTITY-OF-THE-FAKE-FLEET-KEY\n") {
		t.Errorf("fnox read no identity of both keys, one a line, in the tmpfs:\n%s", fnox)
	}
	if left, _ := os.ReadDir(f.prefix + hostKeep); len(left) != 0 {
		t.Errorf("the tmpfs holds %d files after the task, want the identity gone", len(left))
	}
	ran, err := os.ReadFile(f.prefix + hostRan)
	if want := f.git(f.origin, "rev-parse", "main") + "\n"; err != nil || string(ran) != want {
		t.Errorf("ran holds %q, %v; want %q", ran, err, want)
	}
}

// The timer's run stops after the fetch where nothing moved since the last run that ended well, and
// a plan records nothing.
func TestHostTaskStopsWhereNothingMoved(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if code, out := f.run("plan", "--detailed-exitcode"); code != 0 {
		t.Fatalf("the plan exits %d:\n%s", code, out)
	}
	if _, err := os.Stat(f.prefix + hostRan); err == nil {
		t.Error("a plan recorded its commit")
	}
	if code, out := f.run(); code != 0 {
		t.Fatalf("the run exits %d:\n%s", code, out)
	}
	f.env["WS_SECRETS_IF_MOVED"] = "1"
	before := f.log("mise")
	if code, out := f.run(); code != 0 || !strings.Contains(out, "nothing moved") || f.log("mise") != before {
		t.Errorf("the timer's run exits %d and ran mise %q, want 0 and no bootstrap:\n%s", code, f.log("mise"), out)
	}
	if n := strings.Count(f.log("systemd-creds"), "--name=ws-secrets-key"); n != 2 {
		t.Errorf("the secrets key opened %d times, want 2, none for the stop", n)
	}
	f.push("fnox.toml", "root = true\nif_missing = \"error\"\n")
	if code, out := f.run(); code != 0 || f.log("mise") == before {
		t.Errorf("the timer's run after a push exits %d, want 0 and the bootstrap:\n%s", code, out)
	}
}

// A run waits for another, such as the timer's, to end before it fetches.
func TestHostTaskWaitsForTheLock(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	lock, err := os.OpenFile(f.prefix+hostLock, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	cmd := f.command()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(f.clone()); err == nil {
		t.Error("the task fetched while another held the lock")
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the task after the lock: %v", err)
	}
	f.cloned()
}

// A run that was killed leaves its identity in the tmpfs, which the next run clears under the lock.
func TestHostTaskClearsAKilledRunsIdentity(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	stale := f.prefix + hostKeep + "/tmp.killed"
	if err := os.WriteFile(stale, []byte("IDENTITY-OF-A-KILLED-RUN\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := f.run(); code != 0 {
		t.Fatalf("the task exits %d, want 0:\n%s", code, out)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("the identity of a killed run stands after the next run")
	}
}

// A host without a part that setup makes is refused before the fetch, and so is a secrets key that
// does not open, which names the reset. A host without its fleet key names the command that seals
// it.
func TestHostTaskRefusesAHostWithoutItsParts(t *testing.T) {
	t.Parallel()
	for name, mend := range map[string]func(f *fixture){
		"no agent":       func(f *fixture) { _ = os.Remove(f.prefix + hostAgent) },
		"no deploy":      func(f *fixture) { _ = os.Remove(f.prefix + hostDeploy) },
		"no secrets key": func(f *fixture) { _ = os.Remove(f.prefix + hostSealed) },
		"no tmpfs":       func(f *fixture) { f.env["FAKE_FSTYPE"] = "ext4" },
	} {
		f := newFixture(t)
		mend(f)
		code, out := f.run()
		f.refused(code, out, "run ws ubuntu host setup first")
		if _, err := os.Stat(f.clone()); err == nil {
			t.Errorf("%s: the task fetched", name)
		}
	}
	f := newFixture(t)
	_ = os.Remove(f.prefix + hostFleet)
	code, out := f.run()
	f.refused(code, out, "no fleet key "+f.prefix+hostFleet+": on the Mac, run ws macos servers enroll")
	f.refused(code, out, enrollHint)
	if _, err := os.Stat(f.clone()); err == nil {
		t.Error("no fleet key: the task fetched")
	}
	f = newFixture(t)
	f.env["FAKE_OPEN"] = "1"
	code, out = f.run()
	f.refused(code, out, "ubuntu/runbook.md#the-keys-reset")
}
