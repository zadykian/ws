package secrets_test

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The host's paths under the fixture's prefix.
const (
	hostAgent  = "/run/ws/host-agent.sock"
	hostDeploy = "/var/lib/ws/keys/host/deploy.pub"
	hostKeeper = "/var/lib/ws/keeper/keeper.cred"
	hostKeep   = "/run/ws/keep"
	hostLock   = "/run/ws/secrets.lock"
	hostRan    = "/var/lib/ws/keeper/ran"
)

// newHostFixture is a host's fixture: its task is the link in ubuntu/host, with the host's agent
// socket, deploy key, keeper and tmpfs in place.
func newHostFixture(t *testing.T) *fixture {
	f := sideFixture(t, "host")
	f.env["FAKE_ENV"] = "ws,keeper"
	for _, d := range []string{"/run/ws", hostKeep, filepath.Dir(hostDeploy), filepath.Dir(hostKeeper)} {
		if err := os.MkdirAll(f.prefix+d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for p, text := range map[string]string{hostDeploy: "ssh-ed25519 AAAA deploy\n", hostKeeper: "sealed\n"} {
		if err := os.WriteFile(f.prefix+p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A socket's path has a cap of 108 bytes, so the socket starts short and moves in.
	short, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(short) })
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", filepath.Join(short, "a"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	if err := os.Rename(filepath.Join(short, "a"), f.prefix+hostAgent); err != nil {
		t.Fatal(err)
	}
	return f
}

// The host fetches by its agent's deploy key and opens by its keeper, whose identity lives in the
// tmpfs for the run alone. A run that ends well records its commit.
func TestHostTaskRunsTheBootstrapUnderTheKeeper(t *testing.T) {
	f := newHostFixture(t)
	if code, out := f.run(); code != 0 {
		t.Fatalf("the task exits %d, want 0:\n%s", code, out)
	}
	f.cloned()
	bootstrap := "-C " + f.side + " -E ws,keeper bootstrap"
	if got := f.log("mise"); got != bootstrap+"\n" {
		t.Errorf("mise ran %q, want %q", got, bootstrap)
	}
	if got, want := f.log("systemd-creds"), "decrypt --name=ws-keeper "+f.prefix+hostKeeper+" -\n"; got != want {
		t.Errorf("systemd-creds ran %q, want %q", got, want)
	}
	fnox := f.log("fnox")
	if !strings.Contains(fnox, "key="+f.prefix+hostKeep+"/tmp.") || !strings.Contains(fnox, "key_text=IDENTITY-OF-THE-FAKE-KEEPER") {
		t.Errorf("fnox read no identity of the keeper's in the tmpfs:\n%s", fnox)
	}
	if left, _ := os.ReadDir(f.prefix + hostKeep); len(left) != 0 {
		t.Errorf("the tmpfs holds %d files after the task, want the identity gone", len(left))
	}
	ran, err := os.ReadFile(f.prefix + hostRan)
	if want := f.git(f.origin, "rev-parse", "main") + "\n"; err != nil || string(ran) != want {
		t.Errorf("ran holds %q, %v; want %q", ran, err, want)
	}
}

func TestHostTaskFetchesByTheAgentsDeployKey(t *testing.T) {
	f := newHostFixture(t)
	f.env["WS_SECRETS_REPO"] = "git@github.com:o/r.git"
	code, out := f.run()
	f.refused(code, out, "ws macos secrets add HOST")
	ssh := f.log("ssh")
	for _, want := range []string{"-i " + f.prefix + hostDeploy, "-o IdentitiesOnly=yes", "-o IdentityAgent=" + f.prefix + hostAgent} {
		if !strings.Contains(ssh, want) {
			t.Errorf("ssh's arguments lack %q:\n%s", want, ssh)
		}
	}
}

// The timer's run stops after the fetch where nothing moved since the last run that ended well, and
// a plan records nothing.
func TestHostTaskStopsWhereNothingMoved(t *testing.T) {
	f := newHostFixture(t)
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
	if n := strings.Count(f.log("systemd-creds"), "\n"); n != 2 {
		t.Errorf("the keeper opened %d times, want 2, none for the stop", n)
	}
	f.push("fnox.toml", "root = true\nif_missing = \"error\"\n")
	if code, out := f.run(); code != 0 || f.log("mise") == before {
		t.Errorf("the timer's run after a push exits %d, want 0 and the bootstrap:\n%s", code, out)
	}
}

// A run waits for another, such as the timer's, to end before it fetches.
func TestHostTaskWaitsForTheLock(t *testing.T) {
	f := newHostFixture(t)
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
	f := newHostFixture(t)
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

// A host without a part that setup makes is refused before the fetch, and so is a keeper that does
// not open, which names the reset.
func TestHostTaskRefusesAHostWithoutItsParts(t *testing.T) {
	for name, mend := range map[string]func(f *fixture){
		"no agent":  func(f *fixture) { _ = os.Remove(f.prefix + hostAgent) },
		"no deploy": func(f *fixture) { _ = os.Remove(f.prefix + hostDeploy) },
		"no keeper": func(f *fixture) { _ = os.Remove(f.prefix + hostKeeper) },
		"no tmpfs":  func(f *fixture) { f.env["FAKE_FSTYPE"] = "ext4" },
	} {
		f := newHostFixture(t)
		mend(f)
		code, out := f.run()
		f.refused(code, out, "run ws ubuntu host setup first")
		if _, err := os.Stat(f.clone()); err == nil {
			t.Errorf("%s: the task fetched", name)
		}
	}
	f := newHostFixture(t)
	f.env["FAKE_OPEN"] = "1"
	code, out := f.run()
	f.refused(code, out, "ubuntu/runbook.md#the-keys-reset")
}
