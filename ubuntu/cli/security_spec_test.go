package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/ubuntu/values"
)

// The lockout guards and sshd are tried on the fake machine, whose login no change can cut.

const (
	sshdDropIn = "/etc/ssh/sshd_config.d/10-keys-only.conf"
	keysOfRoot = "/root/.ssh/authorized_keys"
)

// securityMachine is a machine, not a container, whose root holds a key, and
// whose checkers pass.
func securityMachine() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0:root:/root:/bin/bash\n")}
	m.Dirs["/root"], m.Dirs["/root/.ssh"] = 0o700, 0o700
	m.Files[keysOfRoot], m.Modes[keysOfRoot] = []byte("ssh-ed25519 AAAA me\n"), 0o600
	m.Results["/usr/sbin/sshd -G -f "+sshdDropIn+".ws-check"] = effecttest.Result{}
	m.Packages = effecttest.Packages{}
	return m
}

// securityUnits loads the specs for the default values on m and u, and returns the security role's
// units in the order they run.
func securityUnits(t *testing.T, m *effecttest.Machine, u *effecttest.Units) []kind.Unit {
	v, err := values.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	all := loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: "guest", Self: selfPath})
	return slices.DeleteFunc(all, func(u kind.Unit) bool { return !strings.Contains(u.Name, "/security-") })
}

// runUnits runs the units as a write does, and returns its error.
func runUnits(t *testing.T, units []kind.Unit) error {
	_, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false)
	return err
}

func TestSecurityUnitsOrder(t *testing.T) {
	t.Parallel()
	var names []string
	for _, u := range securityUnits(t, securityMachine(), &effecttest.Units{}) {
		names = append(names, u.Name)
	}
	want := []string{"keys/security-root", "guard/security-keys", "service/security-sshd"}
	if !slices.Equal(names[:len(want)], want) {
		t.Errorf("order = %q, want root's keys, their guard, then sshd", names)
	}
}

// A run leaves root the keys of WS_KEYS alone, whatever the file held, and a second run changes
// nothing.
func TestSecurityWritesRootsKeysThenSshd(t *testing.T) {
	t.Parallel()
	want := strings.Join(loginkeys.Default().Lines(), "\n") + "\n"
	for name, held := range map[string]string{
		"a key that ws's list lacks": "ssh-ed25519 AAAA me\n",
		"a forced command":           "command=\"echo no\" ssh-ed25519 AAAA me\n",
		"no key":                     "",
	} {
		m := securityMachine()
		m.Files[keysOfRoot] = []byte(held)
		units := securityUnits(t, m, &effecttest.Units{States: map[string]effect.UnitState{"ssh.service": {Active: true}}})
		if err := runUnits(t, units); err != nil || string(m.Files[keysOfRoot]) != want || m.Files[sshdDropIn] == nil {
			t.Errorf("%s: run = %v, root's keys\n%swant\n%sand sshd's file", name, err, m.Files[keysOfRoot], want)
		}
		if got := applyUnit(t, units, "keys/security-root"); got != nil {
			t.Errorf("%s: second plan = %q, want none", name, got)
		}
	}
}

func TestSecurityKeysFailureStopsBeforeSshd(t *testing.T) {
	t.Parallel()
	m := securityMachine()
	delete(m.Files, keysOfRoot)
	m.Links[keysOfRoot] = "/srv/keys"
	if err := runUnits(t, securityUnits(t, m, &effecttest.Units{})); err == nil || !strings.Contains(err.Error(), keysOfRoot+" is a link") {
		t.Fatalf("run = %v, want the link refused", err)
	}
	if _, ok := m.Files[sshdDropIn]; ok {
		t.Errorf("%s was written past the failure", sshdDropIn)
	}
}

func TestSecuritySshdFileLetsRootInByKeyAlone(t *testing.T) {
	t.Parallel()
	m := securityMachine()
	u := &effecttest.Units{States: map[string]effect.UnitState{"ssh.service": {Active: true}}}
	units := securityUnits(t, m, u)
	applyUnit(t, units, "service/security-sshd")
	got := string(m.Files[sshdDropIn])
	if !strings.Contains(got, "PasswordAuthentication no\nKbdInteractiveAuthentication no\n") ||
		!strings.Contains(got, "\nAuthorizedKeysFile .ssh/authorized_keys\n") ||
		!strings.Contains(got, "\nAuthorizedKeysCommand none\nAuthorizedPrincipalsCommand none\nTrustedUserCAKeys none\n") ||
		!strings.Contains(got, "\nPermitRootLogin prohibit-password\n") || m.Modes[sshdDropIn] != 0o644 {
		t.Errorf("the drop-in at %o:\n%s\nwant no password, one source of keys, and root by key alone", m.Modes[sshdDropIn], got)
	}
}

// The Mac's sessions of a host or a guest share one login, so both take more of them than sshd's 10.
func TestSecuritySshdTakesTheMacsSessionsOnOneLogin(t *testing.T) {
	t.Parallel()
	for _, side := range []string{"host", "guest"} {
		m := securityMachine()
		units := sideUnits(t, m, &effecttest.Units{}, side)
		applyUnit(t, units, "service/security-sshd")
		if got := string(m.Files[sshdDropIn]); !strings.Contains(got, "\nMaxSessions 32\n") {
			t.Errorf("the drop-in of a %s:\n%s\nwant MaxSessions 32", side, got)
		}
	}
}

func TestSecuritySshdRefusedLeavesTheLiveFile(t *testing.T) {
	t.Parallel()
	m := securityMachine()
	m.Files[sshdDropIn] = []byte("old\n")
	m.Results["/usr/sbin/sshd -G -f "+sshdDropIn+".ws-check"] = effecttest.Result{Err: errors.New("exit status 255")}
	u := &effecttest.Units{States: map[string]effect.UnitState{"ssh.service": {Active: true}}}
	units := securityUnits(t, m, u)
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "service/security-sshd" })
	p, err := units[i].Step.Plan(t.Context())
	if err == nil {
		err = units[i].Step.Apply(t.Context(), p)
	}
	if err == nil || string(m.Files[sshdDropIn]) != "old\n" || slices.Contains(u.Calls, "reload ssh.service") {
		t.Errorf("apply = %v, drop-in %q, calls %q; want the refusal, the old file and no reload", err, m.Files[sshdDropIn], u.Calls)
	}
}

func TestSecuritySshdReloadsOnceOnAChange(t *testing.T) {
	t.Parallel()
	m := securityMachine()
	m.Files[sshdDropIn] = []byte("old\n")
	u := &effecttest.Units{States: map[string]effect.UnitState{"ssh.service": {Active: true}}}
	units := securityUnits(t, m, u)
	applyUnit(t, units, "service/security-sshd")
	if got := applyUnit(t, units, "service/security-sshd"); got != nil || !slices.Equal(u.Calls, []string{"reload ssh.service"}) {
		t.Errorf("second plan %q, calls %q; want one reload", got, u.Calls)
	}
}
