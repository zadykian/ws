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
WS_VPN_PASSWORD= { provider = "host", value = "fnox-age-batch-v1:YWdl" }
`

// repository is a clone's files once ws-a is added.
func repository() secrets.Files {
	return secrets.Files{secrets.SharedFile: []byte(fnoxWrote), "fnox.ws-a.toml": []byte(profileWrote)}
}

// recipientsOf reads a profile's recipients, and fails the test where it cannot.
func recipientsOf(t *testing.T, text []byte) map[string]string {
	r, err := secrets.Recipients(text, secrets.ProfileProvider)
	if err != nil {
		t.Fatalf("%v in\n%s", err, text)
	}
	return r
}

// A host opens fnox.toml by the fleet key, so its secrets key goes in its profile alone, and
// fnox.toml stays unchanged.
func TestSetHostKeyAddsTheKeyToTheProfileAlone(t *testing.T) {
	t.Parallel()
	f, changed, err := secrets.SetHostKey(repository(), "ws-b", otherRecipient)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"fnox.ws-b.toml"}; !slices.Equal(changed, want) {
		t.Errorf("SetHostKey changed %q, want %q", changed, want)
	}
	if string(f[secrets.SharedFile]) != fnoxWrote {
		t.Errorf("fnox.toml is\n%s\nwant it as it was", f[secrets.SharedFile])
	}
	want := map[string]string{secrets.NanoLabel: recipientB, secrets.BackupLabel: backupKey, "ws-b": otherRecipient}
	if own := recipientsOf(t, f["fnox.ws-b.toml"]); !maps.Equal(own, want) {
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
	t.Parallel()
	f, changed, err := secrets.SetHostKey(repository(), "ws-a", newerRecipient)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"fnox.ws-a.toml"}; !slices.Equal(changed, want) {
		t.Errorf("SetHostKey changed %q, want %q", changed, want)
	}
	r := recipientsOf(t, f["fnox.ws-a.toml"])
	if r["ws-a"] != newerRecipient || len(r) != 3 || slices.Contains(slices.Collect(maps.Values(r)), hostRecipient) {
		t.Errorf("fnox.ws-a.toml's recipients are %v, want ws-a's newer key in place of its older", r)
	}
}

func TestSetHostKeyMovesAKeyFromAnotherLabel(t *testing.T) {
	t.Parallel()
	f, changed, err := secrets.SetHostKey(repository(), "ws-b", hostRecipient)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"fnox.ws-a.toml", "fnox.ws-b.toml"}; !slices.Equal(changed, want) {
		t.Errorf("SetHostKey changed %q, want %q", changed, want)
	}
	if own := recipientsOf(t, f["fnox.ws-b.toml"]); own["ws-b"] != hostRecipient {
		t.Errorf("fnox.ws-b.toml's recipients are %v, want the key under ws-b", own)
	}
	old := recipientsOf(t, f["fnox.ws-a.toml"])
	if _, ok := old["ws-a"]; ok || len(old) != 2 {
		t.Errorf("fnox.ws-a.toml's recipients are %v, want nano and backup alone", old)
	}
	if has, err := secrets.HasSecrets(f["fnox.ws-a.toml"]); !has || err != nil {
		t.Errorf("fnox.ws-a.toml lost its secrets: %v, %v", has, err)
	}
}

func TestSetHostKeyChangesNothingWhereTheKeyIsInPlace(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	for _, c := range [][2]string{{"ws.lan", otherRecipient}, {"nano", otherRecipient}, {"ws-b", "ssh-rsa AAAA"}, {"ws-b", otherHost},
		{"ws-b", hostRecipient + "q"}} {
		if _, _, err := secrets.SetHostKey(repository(), c[0], c[1]); err == nil {
			t.Errorf("SetHostKey takes %q with %q", c[0], c[1])
		}
	}
}

// A secrets key that equals the Nano's, the backup's or the fleet's recipient is no host's alone. A
// host that gave one must not hold a profile by a key that opens more.
func TestSetHostKeyRefusesTheNanoTheBackupAndTheFleet(t *testing.T) {
	t.Parallel()
	nano, backup, fleet := "age1"+strings.Repeat("q", 58), "age1"+strings.Repeat("p", 58), "age1"+strings.Repeat("z", 58)
	in := repository()
	in[secrets.SharedFile] = []byte(strings.NewReplacer(recipientB, nano, backupKey, backup, fleetKey, fleet).
		Replace(string(in[secrets.SharedFile])))
	for _, key := range []string{nano, backup, fleet} {
		if _, _, err := secrets.SetHostKey(in, "ws-b", key); err == nil {
			t.Errorf("SetHostKey takes %s, a recipient of the Nano, the backup or the fleet", key)
		}
	}
}
