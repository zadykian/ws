package gitcfg_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/gitcfg"
)

func TestSettingsIsTheSharedText(t *testing.T) {
	t.Parallel()
	got := gitcfg.Settings(gitcfg.Mac(), gitcfg.Inputs{Key: "/h/k.pub",
		Gh: "/opt/gh", Program: "/h/sign"})
	want := "[user]\n\tname = \"zadykian\"\n\temail = me@zadykian.dev\n" +
		"# Each commit and tag signed with the machine's SSH key, which the allowed signers file trusts for the\n" +
		"# email above. The public key's path, as an agent holds the key, and ssh-keygen finds it there by\n" +
		"# its public half.\n" +
		"\tsigningkey = \"/h/k.pub\"\n" +
		"[gpg]\n\tformat = ssh\n" +
		"[gpg \"ssh\"]\n\tallowedSignersFile = \"/etc/ws/allowed_signers\"\n" +
		"# ssh-keygen with the agent that holds the key, which the program names, so that a shell, a\n" +
		"# unit and an IDE sign alike, whatever agent their environment names.\n" +
		"\tprogram = \"/h/sign\"\n" +
		"[commit]\n\tgpgsign = true\n[tag]\n\tgpgsign = true\n" +
		"# A fetch drops the remote-tracking branches that the remote deleted, a landed pull request's\n" +
		"# say, so that Zed's and lazygit's branch lists hold none.\n" +
		"[fetch]\n\tprune = true\n" +
		"# GitHub CLI's credential helper, byte for byte as `gh auth setup-git` writes it, the space after\n" +
		"# the empty helper's = included, so that running that changes nothing here. The empty helper\n" +
		"# drops any set before it.\n" +
		"[credential \"https://github.com\"]\n\thelper = \n\thelper = !/opt/gh auth git-credential\n" +
		"[credential \"https://gist.github.com\"]\n\thelper = \n\thelper = !/opt/gh auth git-credential\n"
	if got != want {
		t.Errorf("Settings =\n%s\nwant\n%s", got, want)
	}
}

func TestEachSideNamesItsAuthorAndCommitter(t *testing.T) {
	t.Parallel()
	maintainer := gitcfg.Identity{Name: "zadykian", Email: "me@zadykian.dev"}
	bot := gitcfg.Identity{Name: "ws-author[bot]", Email: "366059182+ws-author[bot]@users.noreply.github.com"}
	if got := gitcfg.Maintainer(); got != maintainer {
		t.Errorf("Maintainer = %v, want %v", got, maintainer)
	}
	if got := gitcfg.Bot(); got != bot {
		t.Errorf("Bot = %v, want %v", got, bot)
	}
	if got, want := gitcfg.Mac(), (gitcfg.Commits{Author: maintainer, Committer: maintainer}); got != want {
		t.Errorf("Mac = %v, want %v", got, want)
	}
	got := gitcfg.Settings(gitcfg.Commits{Author: bot, Committer: maintainer}, gitcfg.Inputs{Key: "/h/k.pub"})
	if want := "[user]\n\tname = \"zadykian\"\n\temail = me@zadykian.dev\n"; !strings.HasPrefix(got, want) {
		t.Errorf("Settings of a guest = %q, want it to open with %q", got, want)
	}
	if want := "[author]\n\tname = \"ws-author[bot]\"\n\temail = 366059182+ws-author[bot]@users.noreply.github.com\n"; !strings.Contains(got, want) {
		t.Errorf("Settings of a guest = %q, want the bot as author: %q", got, want)
	}
}

func TestTheReviewerGuestNamesTheReviewersBot(t *testing.T) {
	t.Parallel()
	maintainer := gitcfg.Identity{Name: "zadykian", Email: "me@zadykian.dev"}
	bot := gitcfg.Identity{Name: "ws-review[bot]", Email: "367934234+ws-review[bot]@users.noreply.github.com"}
	if got := gitcfg.ReviewBot(); got != bot {
		t.Errorf("ReviewBot = %v, want %v", got, bot)
	}
	got := gitcfg.Settings(gitcfg.Commits{Author: bot, Committer: maintainer}, gitcfg.Inputs{Key: "/h/k.pub"})
	if want := "[user]\n\tname = \"zadykian\"\n\temail = me@zadykian.dev\n"; !strings.HasPrefix(got, want) {
		t.Errorf("Settings of the reviewer guest = %q, want it to open with %q", got, want)
	}
	if want := "[author]\n\tname = \"ws-review[bot]\"\n\temail = 367934234+ws-review[bot]@users.noreply.github.com\n"; !strings.Contains(got, want) {
		t.Errorf("Settings of the reviewer guest = %q, want the reviewer's bot as author: %q", got, want)
	}
}

func TestSettingsHoldNoAuthorWhereTheCommitterIsIt(t *testing.T) {
	t.Parallel()
	if got := gitcfg.Settings(gitcfg.Mac(), gitcfg.Inputs{Key: "/h/k.pub"}); strings.Contains(got, "[author]") {
		t.Errorf("Settings of the Mac holds an author section:\n%s", got)
	}
}

func TestSettingsWithAKeyCommandNameNoKey(t *testing.T) {
	t.Parallel()
	got := gitcfg.Settings(gitcfg.Mac(), gitcfg.Inputs{KeyCommand: "/h/key"})
	if want := "\tdefaultKeyCommand = \"/h/key\"\n"; !strings.Contains(got, want) || strings.Contains(got, "signingkey =") {
		t.Errorf("Settings = %q, want %q and no user.signingkey", got, want)
	}
}

func TestSettingsQuotesTheKeyAndNamesNoProgramWithoutOne(t *testing.T) {
	t.Parallel()
	got := gitcfg.Settings(gitcfg.Mac(), gitcfg.Inputs{Key: `/h/"k".pub`})
	for _, want := range []string{`signingkey = "/h/\"k\".pub"`} {
		if !strings.Contains(got, want) {
			t.Errorf("Settings lacks %s:\n%s", want, got)
		}
	}
	if strings.Contains(got, "program") {
		t.Errorf("Settings names a program with none given:\n%s", got)
	}
	if strings.Contains(got, "credential") {
		t.Errorf("Settings gives git a credential program with no gh:\n%s", got)
	}
}
