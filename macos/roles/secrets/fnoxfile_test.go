package secrets_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
)

// The clone's files, and recipients of the forms that fnox reads. A value here is a stand-in for
// an age ciphertext.
const (
	sharedFile = cloneDir + "/" + secrets.SharedFile
	backupKey  = "age1qbackup"
	fleetKey   = "age1qfleet"
	hostKey    = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHostA"
	// hostRecipient is ws-a's secrets key, a made-up recipient of the secrets key's form.
	hostRecipient = "age1seckeywsaqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
)

// fnoxWrote is fnox.toml as fnox leaves it once fnox set has added two values: no host's label, as
// a host opens it by the fleet key.
const fnoxWrote = `root = true
if_missing = "error"

[providers.age]
type = "age"

[providers.age.recipients]
nano = "` + recipientB + `"
backup = "` + backupKey + `"
fleet = "` + fleetKey + `"

[secrets]
WS_GITHUB_APP_PRIVATE_KEY= { provider = "age", value = "YWdl" }
OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT= { provider = "age", value = "YWdl" }
`

func TestStartReadsBackAsTheThreeRecipients(t *testing.T) {
	t.Parallel()
	text, err := secrets.Start(recipientB, backupKey, fleetKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"root = true", `if_missing = "error"`} {
		if !strings.Contains(string(text), line+"\n") {
			t.Errorf("Start's text lacks %s:\n%s", line, text)
		}
	}
	conf, ok, err := secrets.Files{secrets.SharedFile: text}.Config(secrets.SharedFile)
	if err != nil || !ok {
		t.Fatalf("Config of Start's text gives %v, %v", ok, err)
	}
	want := map[string]string{secrets.NanoLabel: recipientB, secrets.BackupLabel: backupKey, secrets.FleetLabel: fleetKey}
	if !maps.Equal(conf.Recipients, want) || len(conf.Secrets) != 0 {
		t.Errorf("Config of Start's text gives %+v, want the three recipients and no secret", conf)
	}

	for _, bad := range []string{"", "age1q\"", "AGE1Q", "ssh-ed25519 AAAA"} {
		if _, err := secrets.Start(recipientB, bad, fleetKey); err == nil {
			t.Errorf("Start takes the backup %q, want an error", bad)
		}
		if _, err := secrets.Start(recipientB, backupKey, bad); err == nil {
			t.Errorf("Start takes the fleet %q, want an error", bad)
		}
	}
}

func TestConfigTakesFnoxsInlineSecrets(t *testing.T) {
	t.Parallel()
	conf, ok, err := repository().Config(secrets.SharedFile)
	if err != nil || !ok {
		t.Fatalf("Config gives %v, %v", ok, err)
	}
	if conf.Recipients[secrets.FleetLabel] != fleetKey || len(conf.Recipients) != 3 {
		t.Errorf("Config gives the recipients %v, want nano, backup and fleet", conf.Recipients)
	}
	if want := []string{"OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT", "WS_GITHUB_APP_PRIVATE_KEY"}; !slices.Equal(conf.Secrets, want) {
		t.Errorf("Config gives the secrets %v, want %v", conf.Secrets, want)
	}

	profile := "[providers.host]\ntype = \"age\"\n\n[providers.host.recipients]\n" +
		"ws-a = \"" + hostKey + "\"\n\n[secrets]\nWS_VPN_PASSWORD= { provider = \"host\", value = \"YWdl\" }\n"
	conf, _, err = secrets.Files{"fnox.ws-a.toml": []byte(profile)}.Config("fnox.ws-a.toml")
	if err != nil || conf.Recipients["ws-a"] != hostKey || !slices.Equal(conf.Secrets, []string{"WS_VPN_PASSWORD"}) {
		t.Errorf("Config of a profile's file gives %+v, %v", conf, err)
	}
}

func TestConfigOfAMissingFile(t *testing.T) {
	t.Parallel()
	conf, ok, err := secrets.Files{}.Config(secrets.SharedFile)
	if ok || err != nil || conf.Recipients != nil {
		t.Errorf("Config of no file gives %+v, %v, %v, want nothing and no error", conf, ok, err)
	}
}

func TestConfigRefusesRecipientsOfAnotherForm(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"[providers.age]\ntype = \"age\"\nrecipients = [\"" + backupKey + "\"]\n": "list",
		"[providers.age]\ntype = \"age\"\n\n[providers.age.recipients]\nbackup = \"" + backupKey +
			"\"\n\n[providers.age.recipients.more]\n": "its recipient more is no string",
	} {
		_, _, err := secrets.Files{secrets.SharedFile: []byte(text)}.Config(secrets.SharedFile)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), secrets.SharedFile) {
			t.Errorf("%q gives %v, want an error naming %q", text, err, want)
		}
	}
}

func TestConfigRefusesAnotherProvider(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"[providers.age]\ntype = \"1password\"\n": "1password",
		"[providers.host]\ntype = \"age\"\n":      "[providers.age]",
	} {
		_, _, err := secrets.Files{secrets.SharedFile: []byte(text)}.Config(secrets.SharedFile)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q gives %v, want an error naming %s", text, err, want)
		}
	}
}
