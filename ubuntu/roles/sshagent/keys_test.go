package sshagent

import (
	"context"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

// tss is the group's id in these tests.
const tss = 107

const (
	ciDir     = "/var/lib/ws/keys/guests/ci"
	hostDir   = "/var/lib/ws/keys/host"
	keygenCI  = "env SSH_ASKPASS_REQUIRE=force SSH_ASKPASS=/bin/true ssh-tpm-keygen -t ecdsa -b 256 -C ci -f " + ciDir + "/sign"
	keygenOwn = "env SSH_ASKPASS_REQUIRE=force SSH_ASKPASS=/bin/true ssh-tpm-keygen -t ecdsa -b 256 -C deploy -f " + hostDir + "/deploy"
)

// keysMachine is a host with tss, whose systemd-creds seals each name to a made-up text.
func keysMachine(tpm bool) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files["/etc/group"] = []byte("root:x:0:\ntss:x:107:\n")
	m.Dirs["/var/lib/ws"] = 0o755
	if tpm {
		m.Files[kind.TPMDevice] = nil
		m.Results[keygenCI] = effecttest.Result{}
		m.Results[keygenOwn] = effecttest.Result{}
	}
	for _, name := range []string{"sign", "deploy"} {
		m.Results["systemd-creds encrypt --with-key=host --name="+name+" - -"] = effecttest.Result{Out: []byte("c2VhbGVk\n")}
	}
	return m
}

// settle plans each resource of Keys for guests, and applies its changes, as a run does. It returns
// the headlines, or the first error.
func settle(m *effecttest.Machine, u *effecttest.Units, guests ...string) ([]string, error) {
	rs, err := Keys(m, u, guests)
	if err != nil {
		return nil, err
	}
	var got []string
	for _, r := range rs {
		cs, err := r.Plan(context.Background())
		if err != nil {
			return got, err
		}
		for _, c := range cs {
			if err := c.Apply(context.Background()); err != nil {
				return got, err
			}
			got = append(got, step.Headline(c))
		}
	}
	return got, nil
}

func TestKeysMakesSealedKeysOnceWhereNoTPMIs(t *testing.T) {
	t.Parallel()
	m, u := keysMachine(false), &effecttest.Units{}
	got, err := settle(m, u, "ci")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"make the key " + hostDir + "/deploy.cred, sealed by the host's key, and restart ws-ssh-agent-host.service where it runs",
		"make the key " + ciDir + "/sign.cred, sealed by the host's key, and restart ws-ssh-agent@ci.service where it runs",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("plan %q lacks %q", got, want)
		}
	}
	for p, want := range map[string]effect.Attrs{
		"/var/lib/ws/keys": {GID: tss, Mode: 0o750}, "/var/lib/ws/keys/guests": {GID: tss, Mode: 0o750},
		hostDir: {GID: tss, Mode: 0o750}, ciDir: {GID: tss, Mode: 0o750},
		ciDir + "/sign.cred": {GID: tss, Mode: 0o600}, ciDir + "/sign.pub": {GID: tss, Mode: 0o644},
		hostDir + "/deploy.cred": {GID: tss, Mode: 0o600}, hostDir + "/deploy.pub": {GID: tss, Mode: 0o644},
	} {
		if a, err := m.RootAttrs(p); err != nil || a != want {
			t.Errorf("%s: %+v, %v; want %+v", p, a, err, want)
		}
	}
	// systemd-creds took the key on stdin, and the disk holds its seal and the .pub alone.
	if len(m.Inputs) != 2 || !strings.Contains(m.Inputs[1], "OPENSSH PRIVATE KEY") {
		t.Fatalf("the seal's inputs %d, want two keys in PEM", len(m.Inputs))
	}
	for p, data := range m.Files {
		if strings.Contains(string(data), "PRIVATE KEY") {
			t.Errorf("%s holds a private key in the clear", p)
		}
	}
	signer, err := ssh.ParsePrivateKey([]byte(m.Inputs[1]))
	if err != nil {
		t.Fatal(err)
	}
	pub := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) + " ci\n"
	if string(m.Files[ciDir+"/sign.pub"]) != pub || string(m.Files[ciDir+"/sign.cred"]) != "c2VhbGVk\n" {
		t.Errorf("sign.pub %q, sign.cred %q; want the key's P-256 .pub named ci, and the seal", m.Files[ciDir+"/sign.pub"], m.Files[ciDir+"/sign.cred"])
	}
	if got, err := settle(m, u, "ci"); err != nil || got != nil {
		t.Errorf("second run: %q, %v; want nothing", got, err)
	}
}

func TestKeysMakesKeysInTheTPMWhereOneIs(t *testing.T) {
	t.Parallel()
	m, u := keysMachine(true), &effecttest.Units{}
	got, err := settle(m, u, "ci")
	if err != nil {
		t.Fatal(err)
	}
	want := "make the key " + ciDir + "/sign.tpm in the TPM, and restart ws-ssh-agent@ci.service where it runs"
	if !slices.Contains(got, want) || !slices.Contains(m.Calls, "run "+keygenCI) || !slices.Contains(m.Calls, "run "+keygenOwn) {
		t.Fatalf("plan %q, calls %q; want %q by ssh-tpm-keygen", got, m.Calls, want)
	}
	if len(m.Inputs) != 0 {
		t.Errorf("a TPM's host sealed %d keys, want none", len(m.Inputs))
	}
	// ssh-tpm-keygen leaves its two files, whose modes the run set.
	for _, p := range []string{ciDir + "/sign.tpm", ciDir + "/sign.pub", hostDir + "/deploy.tpm", hostDir + "/deploy.pub"} {
		m.Files[p] = []byte("x")
	}
	if a, _ := m.RootAttrs(ciDir + "/sign.tpm"); a != (effect.Attrs{GID: tss, Mode: 0o640}) {
		t.Errorf("sign.tpm %+v, want root:tss 0640", a)
	}
	if got, err := settle(m, u, "ci"); err != nil || got != nil {
		t.Errorf("second run: %q, %v; want nothing", got, err)
	}
}

func TestKeysReplacesALonePub(t *testing.T) {
	t.Parallel()
	m := keysMachine(true)
	m.Files[ciDir+"/sign.pub"] = []byte("ecdsa-sha2-nistp256 AAAA old\n")
	got, err := settle(m, &effecttest.Units{}, "ci")
	if err != nil {
		t.Fatal(err)
	}
	want := "make the key " + ciDir + "/sign.tpm in the TPM, in place of the lone " + ciDir + "/sign.pub, and restart ws-ssh-agent@ci.service where it runs"
	rm, keygen := slices.Index(m.Calls, "root rm -f -- "+ciDir+"/sign.pub"), slices.Index(m.Calls, "run "+keygenCI)
	if !slices.Contains(got, want) || rm < 0 || keygen < rm {
		t.Errorf("plan %q, calls %q; want %q, the .pub gone before ssh-tpm-keygen", got, m.Calls, want)
	}
}

func TestKeysRefusesAKeyOfTheOtherForm(t *testing.T) {
	t.Parallel()
	for tpm, file := range map[bool]string{false: ciDir + "/sign.tpm", true: ciDir + "/sign.cred"} {
		m := keysMachine(tpm)
		m.Files[file] = []byte("x")
		_, err := settle(m, &effecttest.Units{}, "ci")
		if err == nil || !strings.Contains(err.Error(), file+" is a key of the other form") || !strings.Contains(err.Error(), "#the-keys-reset") {
			t.Errorf("TPM %v with %s: %v, want a refusal that names the reset", tpm, file, err)
		}
		if slices.Contains(m.Calls, "run "+keygenCI) || len(m.Inputs) > 1 {
			t.Errorf("TPM %v: a new key was made over %s", tpm, file)
		}
	}
}

func TestKeysRefusesALinkAtAKeysPath(t *testing.T) {
	t.Parallel()
	// A link's own mode, 0777, never matches, and a change of its mode would reach its target.
	for _, p := range []string{ciDir + "/sign.cred", ciDir + "/sign.pub", ciDir + "/sign.tpm"} {
		m, u := keysMachine(false), &effecttest.Units{}
		if _, err := settle(m, u, "ci"); err != nil {
			t.Fatal(err)
		}
		m.Files["/srv/target"] = m.Files[p]
		delete(m.Files, p)
		m.Links[p] = "/srv/target"
		m.Root[p] = effect.Attrs{Mode: 0o777}
		m.Calls = nil
		_, err := settle(m, u, "ci")
		if err == nil || !strings.Contains(err.Error(), p+" is a link to /srv/target") {
			t.Errorf("a link at %s: %v, want it refused by name", p, err)
		}
		for _, call := range m.Calls {
			if strings.HasPrefix(call, "chown ") || strings.HasPrefix(call, "chmod ") {
				t.Errorf("a link at %s: %q, want no change through it", p, call)
			}
		}
	}
}

func TestKeysSetsTheModesBack(t *testing.T) {
	t.Parallel()
	m, u := keysMachine(false), &effecttest.Units{}
	if _, err := settle(m, u, "ci"); err != nil {
		t.Fatal(err)
	}
	_ = m.Chmod(ciDir+"/sign.cred", 0o644)
	_ = m.Chmod(ciDir+"/sign.pub", 0o600)
	got, err := settle(m, u, "ci")
	want := []string{
		"set owner 0:107 and mode 600 of " + ciDir + "/sign.cred",
		"set owner 0:107 and mode 644 of " + ciDir + "/sign.pub",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("plan %q, %v; want %q", got, err, want)
	}
}

func TestKeysWritesAMissingPubFromItsSeal(t *testing.T) {
	t.Parallel()
	m, u := keysMachine(false), &effecttest.Units{}
	if _, err := settle(m, u, "ci"); err != nil {
		t.Fatal(err)
	}
	pub := m.Files[ciDir+"/sign.pub"]
	delete(m.Files, ciDir+"/sign.pub")
	m.Results["systemd-creds decrypt --name=sign "+ciDir+"/sign.cred -"] = effecttest.Result{Out: []byte(m.Inputs[1])}
	got, err := settle(m, u, "ci")
	if want := []string{"write " + ciDir + "/sign.pub from its key"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("plan %q, %v; want %q", got, err, want)
	}
	if string(m.Files[ciDir+"/sign.pub"]) != string(pub) {
		t.Errorf("sign.pub %q, want %q again", m.Files[ciDir+"/sign.pub"], pub)
	}
}

func TestKeysRestartsARunningAgent(t *testing.T) {
	t.Parallel()
	// A new key restarts an agent that runs, as it loads its key once.
	m := keysMachine(false)
	u := &effecttest.Units{States: map[string]effect.UnitState{"ws-ssh-agent@ci.service": {Active: true}}}
	m.Results["systemctl show -P ControlGroup ws-ssh-agent@ci.service"] = effecttest.Result{Out: []byte(ciGroup + "\n")}
	m.Files["/sys/fs/cgroup"+ciGroup+"/cgroup.procs"] = []byte("42\n")
	m.Links["/proc/42/exe"] = WS
	if _, err := settle(m, u, "ci"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(u.Calls, "restart ws-ssh-agent@ci.service") {
		t.Errorf("calls %q, want the agent restarted with its new key", u.Calls)
	}
}

func TestKeysNeedsTheGroupTSS(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	m.Files["/etc/group"] = []byte("root:x:0:\n")
	if _, err := settle(m, &effecttest.Units{}, "ci"); err == nil || !strings.Contains(err.Error(), "the group tss is missing") {
		t.Errorf("Keys with no tss = %v, want an error", err)
	}
}

func TestKeysMakesTheDirectoryAboveTheKeys(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	delete(m.Dirs, "/var/lib/ws")
	got, err := settle(m, &effecttest.Units{}, "ci")
	if err != nil {
		t.Fatal(err)
	}
	above, keys := slices.Index(got, "create directory /var/lib/ws, owner 0:0, mode 755"), slices.Index(got, "create directory /var/lib/ws/keys, owner 0:"+"107, mode 750")
	if above < 0 || keys < above {
		t.Errorf("plan %q: want /var/lib/ws made before /var/lib/ws/keys", got)
	}
}
