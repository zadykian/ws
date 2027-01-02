package git

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/loginkeys"
)

var (
	nano  = loginkeys.Key{Name: "nano", Line: "ssh-ed25519 AAAAnano", Card: true}
	spare = loginkeys.Key{Name: "spare", Line: "ssh-ed25519 AAAAspare", Card: true}
)

// The lines that trust those cards.
const (
	nanoLine  = "me@zadykian.dev ssh-ed25519 AAAAnano nano"
	spareLine = "me@zadykian.dev ssh-ed25519 AAAAspare spare"
)

// trusted returns the lines of an allowed signers file that ws wrote, but its comments.
func trusted(t *testing.T, text string) []string {
	t.Helper()
	if !file.Ours([]byte(text)) {
		t.Errorf("allowed_signers = %q, want ws's mark on line 1", text)
	}
	return slices.DeleteFunc(strings.Split(strings.TrimSuffix(text, "\n"), "\n"), func(l string) bool { return strings.HasPrefix(l, "#") })
}

// The texts name no one key, and sign through gpg's agent, for any user.
func TestTextsSignByTheCardsThroughGpgsAgent(t *testing.T) {
	t.Parallel()
	texts, err := TextsOf(effecttest.NewMachine(), "/Users/v", loginkeys.List{nano, spare})
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"the wrapper": texts.Keygen, "the key's script": texts.CardKey} {
		if !strings.HasPrefix(text, "#!/bin/sh\n"+file.Header("#")+"\n") {
			t.Errorf("%s = %q, want the header on line 2", name, text)
		}
		if !strings.Contains(text, "SSH_AUTH_SOCK='/Users/v/.gnupg/S.gpg-agent.ssh'\nexport SSH_AUTH_SOCK\n") {
			t.Errorf("%s = %q, want gpg's socket", name, text)
		}
	}
	if got, want := trusted(t, texts.Signers), []string{nanoLine, spareLine}; !slices.Equal(got, want) {
		t.Errorf("allowed_signers trusts %q, want %q", got, want)
	}
}

// A card that left WS_KEYS keeps its line, so that its commits verify, and a second run changes
// nothing. A line that a person deleted stays out.
func TestSignersKeepARetiredCard(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	run := func(cards ...loginkeys.Key) []string {
		texts, err := TextsOf(m, "/Users/v", cards)
		if err != nil {
			t.Fatal(err)
		}
		m.Files["/etc/ws/allowed_signers"] = []byte(texts.Signers)
		return trusted(t, texts.Signers)
	}
	run(nano)
	for range 2 {
		if got, want := run(spare), []string{spareLine, nanoLine}; !slices.Equal(got, want) {
			t.Errorf("with nano retired: allowed_signers trusts %q, want %q", got, want)
		}
	}
	renamed := nano
	renamed.Name = "desk"
	if got, want := run(renamed, spare), []string{"me@zadykian.dev ssh-ed25519 AAAAnano desk", spareLine}; !slices.Equal(got, want) {
		t.Errorf("with nano back as desk: allowed_signers trusts %q, want each key once, %q", got, want)
	}
	m.Files["/etc/ws/allowed_signers"] = []byte(spareLine + "\n")
	if got, want := run(spare), []string{spareLine}; !slices.Equal(got, want) {
		t.Errorf("with nano's line deleted: allowed_signers trusts %q, want %q", got, want)
	}
}

// rootAlone is a machine whose files at a root path root alone may read, as an editor under sudo
// leaves one.
type rootAlone struct{ *effecttest.Machine }

func (rootAlone) ReadRootFile(path string) ([]byte, error) {
	return nil, fmt.Errorf("%s: make it readable by all: %w", path, fs.ErrPermission)
}

// The failure keeps the advice that a read of a root path gives.
func TestTextsOfFailsWhereTheSignersCannotBeRead(t *testing.T) {
	t.Parallel()
	_, err := TextsOf(rootAlone{effecttest.NewMachine()}, "/Users/v", loginkeys.List{nano})
	if want := "cannot read git's allowed signers: /etc/ws/allowed_signers: make it readable by all"; err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Errorf("TextsOf = %v, want %q, as a write would drop a retired card", err, want)
	}
}
