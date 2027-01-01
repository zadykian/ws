package secrets_test

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The host opens its deploy key for the fetch, and its values by the fleet key, whose identity lives
// in the tmpfs for the run alone. A good run records its commit.
func TestHostTaskRunsTheBootstrapUnderTheFleetKey(t *testing.T) {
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
	want := "decrypt --name=ws-fleet-key " + f.prefix + hostFleet + " -\n"
	if got := f.log("systemd-creds"); got != want {
		t.Errorf("systemd-creds ran %q, want %q", got, want)
	}
	want = "decrypt --name=deploy " + f.prefix + hostSeal + " -\n"
	if got := f.log("deploy-creds"); got != want {
		t.Errorf("systemd-creds ran %q for the deploy key, want %q", got, want)
	}
	fnox := f.log("fnox")
	if !strings.Contains(fnox, "key="+f.prefix+hostKeep+"/tmp.") ||
		!strings.Contains(fnox, "key_text=IDENTITY-OF-THE-FAKE-FLEET-KEY\n") {
		t.Errorf("fnox read no identity of the fleet key in the tmpfs:\n%s", fnox)
	}
	f.keepsNoKey()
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
	f.keepsNoKey()
	if n := strings.Count(f.log("systemd-creds"), "--name=ws-fleet-key"); n != 2 {
		t.Errorf("the fleet key opened %d times, want 2, none for the stop", n)
	}
	f.push("fnox.toml", "root = true\nif_missing = \"error\"\n")
	if code, out := f.run(); code != 0 || f.log("mise") == before {
		t.Errorf("the timer's run after a push exits %d, want 0 and the bootstrap:\n%s", code, out)
	}
}

// The timer tries a full run that failed again, though no secret moved since the last one that ended
// well. A plan that finds a change is no failed run.
func TestHostTaskTriesAFailedRunAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if code, out := f.run(); code != 0 {
		t.Fatalf("the run exits %d:\n%s", code, out)
	}
	f.env["FAKE_STATUS"] = "2"
	if code, out := f.run("plan", "--detailed-exitcode"); code != 2 {
		t.Fatalf("the plan exits %d, want 2:\n%s", code, out)
	}
	delete(f.env, "FAKE_STATUS")
	timer := func() (int, string) {
		f.env["WS_SECRETS_IF_MOVED"] = "1"
		defer delete(f.env, "WS_SECRETS_IF_MOVED")
		return f.run()
	}
	if code, out := timer(); code != 0 || !strings.Contains(out, "nothing moved") {
		t.Errorf("the timer's run after the plan exits %d, want 0 and nothing moved:\n%s", code, out)
	}
	f.env["FAKE_STATUS"] = "1"
	if code, out := f.run(); code != 1 {
		t.Fatalf("the failed run exits %d, want the bootstrap's 1:\n%s", code, out)
	}
	delete(f.env, "FAKE_STATUS")
	before := f.log("mise")
	if code, out := timer(); code != 0 || f.log("mise") == before {
		t.Errorf("the timer's run after the failed one exits %d, want 0 and the bootstrap:\n%s", code, out)
	}
	if code, out := timer(); code != 0 || !strings.Contains(out, "nothing moved") {
		t.Errorf("the timer's next run exits %d, want 0 and nothing moved:\n%s", code, out)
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
	if got := f.log("deploy-creds"); got != "" {
		t.Errorf("systemd-creds ran %q while another held the lock, want the deploy key shut", got)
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

// A host without a part that setup makes is refused before the fetch, and so is one
// without the fleet key, which names the command that seals it.
func TestHostTaskRefusesAHostWithoutItsParts(t *testing.T) {
	t.Parallel()
	for name, mend := range map[string]func(f *fixture){
		"no seal":  func(f *fixture) { _ = os.Remove(f.prefix + hostSeal) },
		"no .pub":  func(f *fixture) { _ = os.Remove(f.prefix + hostDeploy) },
		"no tmpfs": func(f *fixture) { f.env["FAKE_FSTYPE"] = "ext4" },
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
}
