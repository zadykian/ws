package secrets_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
)

// recipientX and recipientY are recipients that a person added by hand.
const (
	recipientX = "age1qxxx"
	recipientY = "age1qyyy"
)

func TestWithRecipientsRewritesTheTableAlone(t *testing.T) {
	t.Parallel()
	r := map[string]string{secrets.BackupLabel: backupKey, secrets.NanoLabel: recipientB, secrets.FleetLabel: "age1qnewer"}
	text, err := secrets.WithRecipients([]byte(fnoxWrote), r)
	if want := strings.Replace(fnoxWrote, fleetKey, "age1qnewer", 1); err != nil || string(text) != want {
		t.Errorf("WithRecipients gives %v and\n%s\nwant\n%s", err, text, want)
	}
}

func TestWithRecipientsOrdersTheLabels(t *testing.T) {
	t.Parallel()
	text := "[providers.age.recipients]\ny = \"" + recipientY + "\"\nbackup = \"" + backupKey + "\"\n"
	r := map[string]string{"y": recipientY, "x": recipientX, secrets.FleetLabel: fleetKey, secrets.BackupLabel: backupKey,
		secrets.NanoLabel: recipientB}
	out, err := secrets.WithRecipients([]byte("[providers.age]\ntype = \"age\"\n\n"+text), r)
	want := "[providers.age]\ntype = \"age\"\n\n[providers.age.recipients]\nnano = \"" + recipientB + "\"\nbackup = \"" +
		backupKey + "\"\nfleet = \"" + fleetKey + "\"\nx = \"" + recipientX + "\"\ny = \"" + recipientY + "\"\n"
	if err != nil || string(out) != want {
		t.Errorf("WithRecipients gives %v and\n%s\nwant\n%s", err, out, want)
	}
}

func TestWithRecipientsKeepsAnEmptyTablesBlankLines(t *testing.T) {
	t.Parallel()
	text := "[providers.age]\ntype = \"age\"\n\n[providers.age.recipients]\n\n[secrets]\n"
	out, err := secrets.WithRecipients([]byte(text), map[string]string{"x": recipientX})
	want := "[providers.age]\ntype = \"age\"\n\n[providers.age.recipients]\nx = \"" + recipientX + "\"\n\n[secrets]\n"
	if err != nil || string(out) != want {
		t.Errorf("WithRecipients gives %v and\n%s\nwant\n%s", err, out, want)
	}
}

func TestWithRecipientsRefuses(t *testing.T) {
	t.Parallel()
	table := "[providers.age]\ntype = \"age\"\n\n[providers.age.recipients]\nnano = \"" + recipientB + "\"\n"
	for name, c := range map[string]struct {
		text  string
		r     map[string]string
		words string
	}{
		"no table":       {"[providers.age]\ntype = \"age\"\n", map[string]string{"x": recipientX}, "no table"},
		"a comment":      {table + "# the Nano\n", map[string]string{"x": recipientX}, "# the Nano"},
		"an inline note": {table + "x = \"" + recipientX + "\" # x\n", map[string]string{"x": recipientX}, "would lose"},
		"a bad label":    {table, map[string]string{"x y": recipientX}, "bare key"},
		"a host's key":   {table, map[string]string{"x": hostKey}, "the recipient of x is no age recipient"},
		"a quote":        {table, map[string]string{"x": `age1q" = 1`}, "age1"},
		"a second table": {table + "\n[providers]\nage.recipients.z = \"" + recipientY + "\"\n",
			map[string]string{"x": recipientX}, "reads back"},
	} {
		if _, err := secrets.WithRecipients([]byte(c.text), c.r); err == nil ||
			!strings.Contains(err.Error(), c.words) {
			t.Errorf("%s: WithRecipients gives %v, want an error naming %q", name, err, c.words)
		}
	}
}
