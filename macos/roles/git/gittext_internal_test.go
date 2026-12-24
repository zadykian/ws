package git

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/gitcfg"
	"github.com/zadykian/ws/internal/loginkeys"
)

func TestConfigSharesTheSettingsUnderItsHeader(t *testing.T) {
	t.Parallel()
	in := gitcfg.Inputs{Key: "/h/k.pub", Gh: "/opt/gh"}
	got := config(in)
	for _, want := range []string{
		file.Header("#") + "\n# ~/.gitconfig includes it at its top",
		"\tname = \"zadykian\"\n\temail = me@zadykian.dev\n",
		"\tsigningkey = \"/h/k.pub\"\n",
		"[fetch]\n\tprune = true\n",
		"[credential \"https://github.com\"]\n\thelper = \n\thelper = !/opt/gh auth git-credential\n",
		"\tallowedSignersFile = \"/etc/ws/allowed_signers\"\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("config lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "program") {
		t.Errorf("config names a program with none given:\n%s", got)
	}
	in.Program = "/etc/ws/agent-ssh-keygen"
	if got := config(in); !strings.Contains(got, "\tprogram = \"/etc/ws/agent-ssh-keygen\"\n") {
		t.Errorf("config lacks the program:\n%s", got)
	}
}

// The texts name no one key, and sign through gpg's agent, for any user.
func TestTextsSignByTheCardsThroughGpgsAgent(t *testing.T) {
	t.Parallel()
	texts := TextsOf("/Users/v", loginkeys.List{{Name: "nano", Line: "ssh-ed25519 AAAAnano", Card: true},
		{Name: "spare", Line: "ssh-ed25519 AAAAspare", Card: true}})
	for _, want := range []string{"\tdefaultKeyCommand = \"/etc/ws/card-signing-key\"\n", "\tprogram = \"/etc/ws/agent-ssh-keygen\"\n"} {
		if !strings.Contains(texts.Config, want) {
			t.Errorf("config lacks %q:\n%s", want, texts.Config)
		}
	}
	if strings.Contains(texts.Config, "signingkey =") {
		t.Errorf("config names a key, by which git signs alone:\n%s", texts.Config)
	}
	for name, text := range map[string]string{"the wrapper": texts.Keygen, "the key's script": texts.CardKey} {
		if !strings.HasPrefix(text, "#!/bin/sh\n"+file.Header("#")+"\n") {
			t.Errorf("%s = %q, want the header on line 2", name, text)
		}
		if !strings.Contains(text, "SSH_AUTH_SOCK='/Users/v/.gnupg/S.gpg-agent.ssh'\nexport SSH_AUTH_SOCK\n") {
			t.Errorf("%s = %q, want gpg's socket", name, text)
		}
	}
	want := file.Header("#") + "\nme@zadykian.dev ssh-ed25519 AAAAnano nano\nme@zadykian.dev ssh-ed25519 AAAAspare spare\n"
	if texts.Signers != want {
		t.Errorf("allowed_signers = %q, want %q", texts.Signers, want)
	}
}
