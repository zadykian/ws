package secrets_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
)

// newerKey is ws-a's host key once ws-a is rebuilt, and newerRecipient its secrets key then.
const (
	newerKey       = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHostC"
	newerRecipient = "age1seckeynewerqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
)

// profileWrote is ws-a's profile file as fnox leaves it once fnox -P ws-a set has added a value.
const profileWrote = `# ws-a's own values.
[providers.host]
type = "age"

[providers.host.recipients]
nano = "` + recipientB + `"
backup = "` + backupKey + `"
ws-a = "` + hostRecipient + `"

[secrets]
WS_IKEWARD_PASSWORD= { provider = "host", value = "fnox-age-batch-v1:YWdl" }
`

// repository is a clone's files once ws-a is added.
func repository() secrets.Files {
	return secrets.Files{secrets.SharedFile: []byte(fnoxWrote), "fnox.ws-a.toml": []byte(profileWrote)}
}

// recipientsOf reads a file's recipients, and fails the test where it cannot.
func recipientsOf(t *testing.T, text []byte, provider string) map[string]string {
	r, err := secrets.Recipients(text, provider)
	if err != nil {
		t.Fatalf("%v in\n%s", err, text)
	}
	return r
}

func TestSetHostKeyAddsTheKeyToBothLists(t *testing.T) {
	f, changed, err := secrets.SetHostKey(repository(), "ws-b", otherRecipient)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{secrets.SharedFile, "fnox.ws-b.toml"}; !slices.Equal(changed, want) {
		t.Errorf("SetHostKey changed %q, want %q", changed, want)
	}
	shared := recipientsOf(t, f[secrets.SharedFile], secrets.SharedProvider)
	if shared["ws-b"] != otherRecipient || shared["ws-a"] != hostRecipient || len(shared) != 4 {
		t.Errorf("fnox.toml's recipients are %v, want ws-b's beside the others", shared)
	}
	want := map[string]string{secrets.NanoLabel: recipientB, secrets.BackupLabel: backupKey, "ws-b": otherRecipient}
	if own := recipientsOf(t, f["fnox.ws-b.toml"], secrets.ProfileProvider); !maps.Equal(own, want) {
		t.Errorf("fnox.ws-b.toml's recipients are %v, want %v", own, want)
	}
	if has, err := secrets.HasSecrets(f["fnox.ws-b.toml"]); has || err != nil {
		t.Errorf("a new profile file holds a secret: %v, %v", has, err)
	}
	if !strings.Contains(string(f["fnox.ws-b.toml"]), "fnox -P ws-b set NAME --provider host") {
		t.Errorf("a new profile file says not how to set a value:\n%s", f["fnox.ws-b.toml"])
	}
}

func TestSetHostKeyReplacesTheHostsOlderKey(t *testing.T) {
	f, changed, err := secrets.SetHostKey(repository(), "ws-a", newerRecipient)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{secrets.SharedFile, "fnox.ws-a.toml"}; !slices.Equal(changed, want) {
		t.Errorf("SetHostKey changed %q, want %q", changed, want)
	}
	for name, provider := range map[string]string{secrets.SharedFile: secrets.SharedProvider, "fnox.ws-a.toml": secrets.ProfileProvider} {
		r := recipientsOf(t, f[name], provider)
		if r["ws-a"] != newerRecipient || len(r) != 3 || slices.Contains(slices.Collect(maps.Values(r)), hostRecipient) {
			t.Errorf("%s's recipients are %v, want ws-a's newer key in place of its older", name, r)
		}
	}
}

func TestSetHostKeyMovesAKeyFromAnotherLabel(t *testing.T) {
	f, changed, err := secrets.SetHostKey(repository(), "ws-b", hostRecipient)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{secrets.SharedFile, "fnox.ws-a.toml", "fnox.ws-b.toml"}; !slices.Equal(changed, want) {
		t.Errorf("SetHostKey changed %q, want %q", changed, want)
	}
	if shared := recipientsOf(t, f[secrets.SharedFile], secrets.SharedProvider); shared["ws-a"] != "" || shared["ws-b"] != hostRecipient {
		t.Errorf("fnox.toml's recipients are %v, want the key under ws-b alone", shared)
	}
	old := recipientsOf(t, f["fnox.ws-a.toml"], secrets.ProfileProvider)
	if _, ok := old["ws-a"]; ok || len(old) != 2 {
		t.Errorf("fnox.ws-a.toml's recipients are %v, want nano and backup alone", old)
	}
	if has, err := secrets.HasSecrets(f["fnox.ws-a.toml"]); !has || err != nil {
		t.Errorf("fnox.ws-a.toml lost its secrets: %v, %v", has, err)
	}
}

func TestSetHostKeyChangesNothingWhereTheKeyIsInPlace(t *testing.T) {
	in := repository()
	f, changed, err := secrets.SetHostKey(in, "ws-a", hostRecipient)
	if err != nil || len(changed) != 0 {
		t.Fatalf("SetHostKey changed %q, %v, want nothing", changed, err)
	}
	for name, text := range in {
		if string(f[name]) != string(text) {
			t.Errorf("%s changed:\n%s", name, f[name])
		}
	}
}

func TestSetHostKeyKeepsEveryOtherByte(t *testing.T) {
	in := repository()
	f, _, err := secrets.SetHostKey(in, "ws-a", newerRecipient)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range in {
		want := strings.ReplaceAll(string(text), hostRecipient, newerRecipient)
		if string(f[name]) != want {
			t.Errorf("%s is\n%s\nwant\n%s", name, f[name], want)
		}
	}
}

func TestSetHostKeyRefusesARepositoryWithoutNanoOrBackup(t *testing.T) {
	for name, f := range map[string]secrets.Files{
		"no fnox.toml": {},
		"no nano":      {secrets.SharedFile: []byte(strings.Replace(fnoxWrote, "nano = ", "yubi = ", 1))},
		"no backup":    {secrets.SharedFile: []byte(strings.Replace(fnoxWrote, "backup = ", "spare = ", 1))},
	} {
		if _, _, err := secrets.SetHostKey(f, "ws-b", otherRecipient); err == nil || !strings.Contains(err.Error(), "secrets init") {
			t.Errorf("%s: SetHostKey gives %v, want an error naming secrets init", name, err)
		}
	}
}

func TestSetHostKeyRefusesAHostnameOrKeyOfAnotherForm(t *testing.T) {
	for _, c := range [][2]string{{"ws.lan", otherRecipient}, {"nano", otherRecipient}, {"ws-b", "ssh-rsa AAAA"}, {"ws-b", otherHost},
		{"ws-b", hostRecipient + "q"}} {
		if _, _, err := secrets.SetHostKey(repository(), c[0], c[1]); err == nil {
			t.Errorf("SetHostKey takes %q with %q", c[0], c[1])
		}
	}
}

// A secrets key that equals the Nano's or the backup's recipient is no host's: a host that gave one
// must not change the label of either.
func TestSetHostKeyAndDropKeyRefuseTheNanoAndTheBackup(t *testing.T) {
	nano, backup := "age1"+strings.Repeat("q", 58), "age1"+strings.Repeat("p", 58)
	in := repository()
	in[secrets.SharedFile] = []byte(strings.NewReplacer(recipientB, nano, backupKey, backup).Replace(string(in[secrets.SharedFile])))
	for _, key := range []string{nano, backup} {
		if _, _, err := secrets.SetHostKey(in, "ws-b", key); err == nil {
			t.Errorf("SetHostKey takes %s, a recipient of the Nano or the backup", key)
		}
		if _, _, _, err := secrets.DropKey(in, key); err == nil {
			t.Errorf("DropKey takes %s, a recipient of the Nano or the backup", key)
		}
	}
}

func TestDropKeyTakesTheKeyFromEveryList(t *testing.T) {
	in := repository()
	in["fnox.ws-b.toml"] = []byte(strings.ReplaceAll(profileWrote, "ws-a = ", "ws-b = "))
	f, changed, labels, err := secrets.DropKey(in, hostRecipient)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{secrets.SharedFile, "fnox.ws-a.toml", "fnox.ws-b.toml"}; !slices.Equal(changed, want) {
		t.Errorf("DropKey changed %q, want %q", changed, want)
	}
	if want := []string{"ws-a", "ws-b"}; !slices.Equal(labels, want) {
		t.Errorf("DropKey's labels are %q, want %q", labels, want)
	}
	for name, provider := range map[string]string{
		secrets.SharedFile: secrets.SharedProvider, "fnox.ws-a.toml": secrets.ProfileProvider, "fnox.ws-b.toml": secrets.ProfileProvider,
	} {
		r := recipientsOf(t, f[name], provider)
		if slices.Contains(slices.Collect(maps.Values(r)), hostRecipient) || len(r) != 2 {
			t.Errorf("%s's recipients are %v, want nano and backup alone", name, r)
		}
		if want := strings.ReplaceAll(strings.ReplaceAll(string(in[name]), `ws-a = "`+hostRecipient+`"`+"\n", ""),
			`ws-b = "`+hostRecipient+`"`+"\n", ""); string(f[name]) != want {
			t.Errorf("%s is\n%s\nwant\n%s", name, f[name], want)
		}
	}
}

// A guest's host key of old stays in the tables until its drop, which takes it and the guest's
// profile, as no guest holds a secret now. A secrets key's profile stays.
func TestDropKeyTakesAGuestsHostKeyAndProfile(t *testing.T) {
	in := repository()
	in["fnox.ws-g.toml"] = []byte(strings.ReplaceAll(profileWrote, `ws-a = "`+hostRecipient, `ws-g = "`+otherHost))
	f, changed, labels, err := secrets.DropKey(in, otherHost)
	if err != nil || !slices.Equal(changed, []string{"fnox.ws-g.toml"}) || !slices.Equal(labels, []string{"ws-g"}) {
		t.Fatalf("DropKey gives %q, %q, %v, want fnox.ws-g.toml and ws-g", changed, labels, err)
	}
	if _, ok := f["fnox.ws-g.toml"]; ok {
		t.Error("the guest's profile stays")
	}
	if string(f["fnox.ws-a.toml"]) != string(in["fnox.ws-a.toml"]) || string(f[secrets.SharedFile]) != string(in[secrets.SharedFile]) {
		t.Error("the drop of a guest changed the host's files")
	}
	in["fnox.ws-g.toml"] = []byte(strings.ReplaceAll(profileWrote, `ws-a = "`+hostRecipient, `ws-a = "`+otherHost))
	f, changed, _, err = secrets.DropKey(in, otherHost)
	if err != nil || !slices.Equal(changed, []string{"fnox.ws-g.toml"}) || f["fnox.ws-g.toml"] == nil {
		t.Errorf("a key under another label gives %q, %v; want the file kept, its recipient gone", changed, err)
	}
}

func TestDropKeyOfNoRecipientChangesNothing(t *testing.T) {
	for name, in := range map[string]secrets.Files{"a repository": repository(), "no fnox.toml": {}} {
		f, changed, labels, err := secrets.DropKey(in, otherRecipient)
		if err != nil || len(changed) != 0 || len(labels) != 0 {
			t.Errorf("%s: DropKey gives %q, %q, %v, want nothing", name, changed, labels, err)
		}
		for file, text := range in {
			if string(f[file]) != string(text) {
				t.Errorf("%s: %s changed", name, file)
			}
		}
	}
	if _, _, _, err := secrets.DropKey(repository(), "ssh-rsa AAAA"); err == nil {
		t.Error("DropKey takes a key of another form")
	}
}
