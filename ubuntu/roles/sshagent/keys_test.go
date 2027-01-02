package sshagent

import (
	"context"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
)

const (
	ciDir   = "/var/lib/ws/keys/guests/ci"
	hostDir = "/var/lib/ws/keys/host"
)

// keysMachine is a host whose systemd-creds seals each name to a made-up text, by the key that a
// host with a TPM, or with none, takes.
func keysMachine(tpm bool) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs["/var/lib/ws"] = 0o755
	by := "host"
	if tpm {
		m.Files["/dev/tpmrm0"] = nil
		by = "host+tpm2"
	}
	for _, name := range []string{"sign-ci", "deploy"} {
		m.Results["systemd-creds encrypt --with-key="+by+" --name="+name+" - -"] = effecttest.Result{Out: []byte("c2VhbGVk\n")}
	}
	return m
}

// The commands that open the host's seal and ci's, each by the name in it.
const (
	openDeploy = "systemd-creds decrypt --name=deploy " + hostDir + "/deploy.cred -"
	openSign   = "systemd-creds decrypt --name=sign-ci " + ciDir + "/sign.cred -"
)

// openSeals lets each seal of an earlier run open once, as ws clears what it read: the host's key was
// sealed first, and ci's next.
func openSeals(m *effecttest.Machine) {
	for i, open := range []string{openDeploy, openSign} {
		if i < len(m.Inputs) {
			m.Results[open] = effecttest.Result{Out: []byte(m.Inputs[i])}
		}
	}
}

// settle is a run that opens each seal.
func settle(m *effecttest.Machine, guests ...string) ([]string, error) {
	openSeals(m)
	return run(m, guests...)
}

// run plans each resource of Keys for guests, and applies its changes, as a run does. It returns the
// headlines, or the first error.
func run(m *effecttest.Machine, guests ...string) ([]string, error) {
	var got []string
	for _, r := range Keys(m, guests) {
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

// pubOf is the .pub's line of the private key text, named comment.
func pubOf(t *testing.T, text, comment string) string {
	t.Helper()
	signer, err := ssh.ParsePrivateKey([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) + " " + comment + "\n"
}

func TestKeysMakesSealedKeysOnce(t *testing.T) {
	t.Parallel()
	// The TPM's key seals beside the host's where there is one, so a copy of the disk alone opens none.
	for tpm, by := range map[bool]string{false: "host", true: "host+tpm2"} {
		sealedOnce(t, keysMachine(tpm), by)
	}
}

// sealedOnce checks that a run on m makes each key sealed by the key by, and that the next has
// nothing to do.
func sealedOnce(t *testing.T, m *effecttest.Machine, by string) {
	t.Helper()
	got, err := settle(m, "ci")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"make the key " + hostDir + "/deploy.cred, sealed by the key " + by,
		"make the key " + ciDir + "/sign.cred, sealed by the key " + by,
	} {
		if !slices.Contains(got, want) {
			t.Errorf("plan %q lacks %q", got, want)
		}
	}
	for p, want := range map[string]effect.Attrs{
		"/var/lib/ws/keys": {Mode: 0o700}, "/var/lib/ws/keys/guests": {Mode: 0o700},
		hostDir: {Mode: 0o700}, ciDir: {Mode: 0o700},
		ciDir + "/sign.cred": {Mode: 0o600}, ciDir + "/sign.pub": {Mode: 0o644},
		hostDir + "/deploy.cred": {Mode: 0o600}, hostDir + "/deploy.pub": {Mode: 0o644},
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
	pub := pubOf(t, m.Inputs[1], "ci")
	if string(m.Files[ciDir+"/sign.pub"]) != pub || string(m.Files[ciDir+"/sign.cred"]) != "c2VhbGVk\n" {
		t.Errorf("sign.pub %q, sign.cred %q; want the key's P-256 .pub named ci, and the seal", m.Files[ciDir+"/sign.pub"], m.Files[ciDir+"/sign.cred"])
	}
	if got, err := settle(m, "ci"); err != nil || got != nil {
		t.Errorf("second run: %q, %v; want nothing", got, err)
	}
}

func TestKeysReplacesALonePub(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	m.Files[ciDir+"/sign.pub"] = []byte("ecdsa-sha2-nistp256 AAAA old\n")
	if _, err := settle(m, "ci"); err != nil {
		t.Fatal(err)
	}
	if got, want := string(m.Files[ciDir+"/sign.pub"]), pubOf(t, m.Inputs[1], "ci"); got != want {
		t.Errorf("sign.pub %q, want the new key's %q", got, want)
	}
}

func TestKeysRefusesALinkAtAKeysPath(t *testing.T) {
	t.Parallel()
	// A link's own mode, 0777, never matches, and a change of its mode would reach its target.
	for _, p := range []string{ciDir + "/sign.cred", ciDir + "/sign.pub"} {
		m := keysMachine(false)
		if _, err := settle(m, "ci"); err != nil {
			t.Fatal(err)
		}
		m.Files["/srv/target"] = m.Files[p]
		delete(m.Files, p)
		m.Links[p] = "/srv/target"
		m.Root[p] = effect.Attrs{Mode: 0o777}
		m.Calls = nil
		_, err := settle(m, "ci")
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
	m := keysMachine(false)
	if _, err := settle(m, "ci"); err != nil {
		t.Fatal(err)
	}
	_ = m.Chmod(ciDir+"/sign.cred", 0o644)
	_ = m.Chmod(ciDir+"/sign.pub", 0o600)
	got, err := settle(m, "ci")
	want := []string{
		"set owner 0:0 and mode 600 of " + ciDir + "/sign.cred",
		"set owner 0:0 and mode 644 of " + ciDir + "/sign.pub",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("plan %q, %v; want %q", got, err, want)
	}
}

func TestKeysMakesTheDirectoryAboveTheKeys(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	delete(m.Dirs, "/var/lib/ws")
	got, err := settle(m, "ci")
	if err != nil {
		t.Fatal(err)
	}
	above, keys := slices.Index(got, "create directory /var/lib/ws, owner 0:0, mode 755"), slices.Index(got, "create directory /var/lib/ws/keys, owner 0:0, mode 700")
	if above < 0 || keys < above {
		t.Errorf("plan %q: want /var/lib/ws made before /var/lib/ws/keys", got)
	}
}

func TestKeysKeepsTheKeyOfAGuestThatLeftTheList(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	if _, err := settle(m, "ci"); err != nil {
		t.Fatal(err)
	}
	if got, err := settle(m); err != nil || got != nil {
		t.Errorf("a run with no guest: %q, %v; want nothing", got, err)
	}
	if _, ok := m.Files[ciDir+"/sign.cred"]; !ok {
		t.Error("the seal of the guest that left is gone, want it kept")
	}
}

// A socket unit that made the two directories would have left them 0700, shut to a guest's id.
func TestKeysOpensTheDirectoriesAboveTheSockets(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	got, err := settle(m, "ci")
	if err != nil {
		t.Fatal(err)
	}
	above, guests := slices.Index(got, "create directory /run/ws, owner 0:0, mode 755"), slices.Index(got, "create directory /run/ws/guests, owner 0:0, mode 755")
	if above < 0 || guests < above {
		t.Errorf("plan %q: want /run/ws made before /run/ws/guests", got)
	}
	m.Dirs["/run/ws/guests"] = 0o700
	if got, err := settle(m, "ci"); err != nil || !slices.Equal(got, []string{"set owner 0:0 and mode 755 of /run/ws/guests"}) {
		t.Errorf("a closed /run/ws/guests: %q, %v; want its mode set", got, err)
	}
}
