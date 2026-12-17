package git

import (
	"strings"
	"testing"
)

// noted returns the notes of ~/.gitconfig's text rc, joined, where the include is to be added or not.
func noted(t *testing.T, g shadow, rc string, adding bool) string {
	notes, err := g.notes(t.Context(), []byte(rc), adding)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(notes, "\n")
}

const included = "[include]\n\tpath = /etc/ws/gitconfig\n"

func TestGitconfigNamesGitsXDGFileSettingsWhereItAddsTheInclude(t *testing.T) {
	t.Parallel()
	m, sm, g := gitFixture()
	m.Files["/home/ws/.config/git/config"] = []byte("[user]\n\temail = other@x\n")
	sm.answers["[core]"] = "core.editor\n"
	sm.answers["[user]"] = "user.email\n"
	want := "/home/ws/.config/git/config's settings of user.email come before the include in ~/.gitconfig, " +
		"so /etc/ws/gitconfig's win over them"
	if all := noted(t, g, "[core]\n\teditor = vi\n", true); !strings.Contains(all, want) || strings.Contains(all, "other@x") {
		t.Errorf("said %q", all)
	}
}
