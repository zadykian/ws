package secrets_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

const waitingURL = "https://github.com/o/n/pull/9"

// Any change of ws's that waits stops another, whichever command left it. A pull request of a
// person's own branch stops none.
func TestOpenChangeRefusesWhileAnotherWaits(t *testing.T) {
	t.Parallel()
	for branch, waits := range map[string]bool{
		"ws/init-20261119-170000": true, "ws/remove-lab-20261119-170000": true,
		"new-token": false, "fix/ws/readme": false,
	} {
		m := cloneable()
		m.Results[secretstest.PullsLine] = effecttest.Result{Out: []byte(branch + "\t" + waitingURL + "\n")}
		c, err := secrets.OpenChange(t.Context(), m, func(string) string { return "" }, keyFile, "then go on")
		if !waits {
			if err != nil {
				t.Errorf("OpenChange beside %s gives %v, want the change", branch, err)
			}
			continue
		}
		want := "a change of the secrets waits in " + waitingURL + ": merge it once its checks pass, or close it, then go on"
		if c != nil || err == nil || err.Error() != want {
			t.Errorf("OpenChange beside %s gives %v, want %q", branch, err, want)
		}
		if m.Calls[len(m.Calls)-1] != "run rm -rf "+cloneBase {
			t.Errorf("the refusal beside %s leaves the clone: %q", branch, m.Calls)
		}
	}
}

// labelled is a fnox.toml with the recipients nano and backup, and end is its last lines.
func labelled(end string) string {
	return "[providers.age]\ntype = \"age\"\n\n[providers.age.recipients]\nnano = \"age1n\"\n" +
		"backup = \"age1b\"\n\n[secrets]\n" + end
}

// Land takes the edited files and no other. It encrypts fnox.toml once, though two edits changed it.
// fnox.local.toml is a checkout's own.
func TestLandTakesTheEditedFilesAndEncryptsOnce(t *testing.T) {
	t.Parallel()
	mac := secretstest.New(effecttest.NewMachine(), map[string]string{
		"fnox.toml":       labelled("A = { provider = \"age\", value = \"YWdl\" }\n"),
		"fnox.local.toml": labelled(""), "fnox.toml.orig": labelled(""),
	})
	c, err := secrets.OpenChange(t.Context(), mac, func(string) string { return "" }, keyFile, "")
	if err != nil {
		t.Fatal(err)
	}
	var fleet *age.X25519Identity
	for range 2 {
		if fleet, err = c.NewFleet(&sealAge{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(mac.Fnoxed()) != 0 || !slices.Contains(mac.Calls, "write "+mac.Dir+"/fnox.toml 644") {
		t.Errorf("the edits ran fnox, or left the clone as it was: %q", mac.Calls)
	}
	if _, err := c.Land(t.Context(), &strings.Builder{}, landing); err != nil {
		t.Fatal(err)
	}
	if got, want := mac.Fnoxed(), [][]string{{"reencrypt", "-p", "age", "-f"}}; !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Land ran fnox %q, want %q", got, want)
	}
	files := []string{"fnox.toml", "fleet.age"}
	if landed := mac.Landed(); len(landed) != 1 || !slices.Equal(landed[0].Files, files) {
		t.Errorf("Land landed %+v, want the files %q", landed, files)
	}
	if shared := mac.Files()["fnox.toml"]; !strings.Contains(shared, "fleet = \""+fleet.Recipient().String()+"\"\n") {
		t.Errorf("fnox.toml is\n%s\nwant the last fleet key's recipient in it", shared)
	}
}

// A file of no value has nothing to encrypt, and fnox would ask for the Nano all the same.
func TestLandRunsNoFnoxOnAFileOfNoValue(t *testing.T) {
	t.Parallel()
	mac := secretstest.New(effecttest.NewMachine(), map[string]string{"fnox.toml": labelled("")})
	c, err := secrets.OpenChange(t.Context(), mac, func(string) string { return "" }, keyFile, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.NewFleet(&sealAge{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Land(t.Context(), &strings.Builder{}, landing); err != nil || len(mac.Fnoxed()) != 0 {
		t.Errorf("Land gives %v and ran fnox %q, want none", err, mac.Fnoxed())
	}
}

// fnox set adds to a file whose values are encrypted to its recipients, and Land encrypts it no
// second time.
func TestDeclareEncryptsTheStaleValuesFirst(t *testing.T) {
	t.Parallel()
	mac := secretstest.New(effecttest.NewMachine(),
		map[string]string{"fnox.toml": labelled("A = { provider = \"age\", value = \"YWdl\" }\n")})
	c, err := secrets.OpenChange(t.Context(), mac, func(string) string { return "" }, keyFile, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.NewFleet(&sealAge{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Declare(t.Context(), "B"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Land(t.Context(), &strings.Builder{}, landing); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"reencrypt", "-p", "age", "-f"}, {"set", "B", "--provider", "age"}}
	if got := mac.Fnoxed(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("the change ran fnox %q, want %q", got, want)
	}
}

// fleetChange is a change whose fleet.age is sealed to nano and gives fnox.toml's recipient fleet.
// Its Mac's key file holds nano's identity among comments. set changes the files before it opens.
func fleetChange(t *testing.T, nano *age.X25519Identity, set func(*effecttest.Machine)) (*secrets.Change, *age.X25519Identity) {
	t.Helper()
	backup := newIdentity(t).Recipient().String()
	id, file, err := secrets.NewFleet(secrets.PluginAge{}, nano.Recipient().String(), backup)
	if err != nil {
		t.Fatal(err)
	}
	text, err := secrets.Start(nano.Recipient().String(), backup, id.Recipient().String())
	if err != nil {
		t.Fatal(err)
	}
	m := cloneable()
	m.Files[sharedFile], m.Files[fleetFile] = text, file
	m.Files[keyFile] = []byte("# the Nano's stub\n" + nano.String() + "\n")
	set(m)
	return opened(t, m), id
}

func TestFleetOpensByTheKeyFilesIdentities(t *testing.T) {
	t.Parallel()
	c, want := fleetChange(t, newIdentity(t), func(*effecttest.Machine) {})
	id, err := c.Fleet(secrets.PluginAge{})
	if err != nil || id.String() != want.String() {
		t.Errorf("Fleet gives another identity, or %v", err)
	}
}

// fleetRecipient puts line in place of that of the recipient fleet in the clone's fnox.toml.
func fleetRecipient(m *effecttest.Machine, line string) {
	m.Files[sharedFile] = regexp.MustCompile(`(?m)^fleet = .*\n`).ReplaceAll(m.Files[sharedFile], []byte(line))
}

// A refusal says what to run, and quotes no identity. A key that fnox.toml does not name is refused
// too: a host that took it would open no shared value.
func TestFleetRefuses(t *testing.T) {
	t.Parallel()
	nano := newIdentity(t)
	for name, c := range map[string]struct {
		set  func(m *effecttest.Machine)
		want string
	}{
		"no fleet.age":       {func(m *effecttest.Machine) { delete(m.Files, fleetFile) }, "fleet.age is gone: restore it"},
		"no fnox.toml":       {func(m *effecttest.Machine) { delete(m.Files, sharedFile) }, "run ws macos secrets init"},
		"no recipient fleet": {func(m *effecttest.Machine) { fleetRecipient(m, "") }, "fnox.toml has no recipient fleet: run ws macos secrets init first"},
		"another recipient": {func(m *effecttest.Machine) { fleetRecipient(m, "fleet = \""+fleetKey+"\"\n") },
			"fleet.age holds another key than the recipient fleet of fnox.toml: drop that recipient by a pull request, then run ws macos secrets init"},
		"a list of recipients": {func(m *effecttest.Machine) {
			m.Files[sharedFile] = []byte("[providers.age]\ntype = \"age\"\nrecipients = [\"" + backupKey + "\"]\n")
		}, "fnox.toml: the provider age: its recipients are a list"},
		"no identity":         {func(m *effecttest.Machine) { m.Files[keyFile] = []byte("# none\n") }, "holds no age identity"},
		"another Nano's":      {func(m *effecttest.Machine) { m.Files[keyFile] = []byte(newIdentity(t).String()) }, "cannot open fleet.age"},
		"a file of no age":    {func(m *effecttest.Machine) { m.Files[fleetFile] = []byte("x") }, "cannot open fleet.age"},
		"no key file to read": {func(m *effecttest.Machine) { delete(m.Files, keyFile) }, "cannot read fnox's key file"},
	} {
		change, _ := fleetChange(t, nano, c.set)
		_, err := change.Fleet(secrets.PluginAge{})
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "AGE-SECRET-KEY-1") {
			t.Errorf("%s: Fleet gives %v, want %q", name, err, c.want)
		}
	}
}
