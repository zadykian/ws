package claude_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/gitcfg"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	guestRules = "/root/.claude/rules/ws-guest.md"
	// rulesCap is the lines that claude loads into a session of one machine, the files summed.
	rulesCap = 60
)

// rulesHeader is the first line of each rules file: ws's header in Markdown's comment.
var rulesHeader = file.Header("<!--") + " -->"

// guestRulesOf writes ws-guest.md on a guest of the values yml, and returns it.
func guestRulesOf(t *testing.T, yml string) string {
	m, us, _ := guest(t, yml)
	rolestest.Apply(t, rolestest.Unit(t, us, "file/claude-rules-guest"))
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/claude-rules-guest")); got != nil {
		t.Errorf("%q: second plan = %q, want none", yml, got)
	}
	if mode := m.Modes[guestRules]; mode != 0o644 {
		t.Errorf("%q: mode = %o, want 644", yml, mode)
	}
	return string(m.Files[guestRules])
}

// sharedRules is ws.md, which each side links.
func sharedRules(t *testing.T) string {
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "claudecfg", "files", "rules", "ws.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func lines(text string) int { return strings.Count(text, "\n") }

// Two facts are tied to a value in code. The bot that a guest's calls and commits name is
// internal/gitcfg's, and the address a port goes on is the values'. The role's page lists the
// others' sources.
func TestGuestRulesStateTheGuestsFacts(t *testing.T) {
	t.Parallel()
	const publish = "WS_DOCKER_PUBLISH_IP: 10.9.8.7\n"
	for _, c := range []struct {
		yml       string
		bot, not  gitcfg.Identity
		app, none string
	}{
		{publish, gitcfg.Bot(), gitcfg.ReviewBot(), "`ws-author`", "`ws-review`"},
		{publish + "WS_REVIEW: {}\n", gitcfg.ReviewBot(), gitcfg.Bot(), "`ws-review`", "`ws-author`"},
	} {
		text := guestRulesOf(t, c.yml)
		if first, _, _ := strings.Cut(text, "\n"); first != rulesHeader {
			t.Errorf("%q: first line %q, want %q", c.yml, first, rulesHeader)
		}
		for _, want := range []string{"10.9.8.7", "`" + c.bot.Name + "`", c.app, "gh auth login", "ssh agent", "memory"} {
			if !strings.Contains(text, want) {
				t.Errorf("%q: rules lack %q:\n%s", c.yml, want, text)
			}
		}
		for _, not := range []string{c.not.Name, c.none} {
			if strings.Contains(text, not) {
				t.Errorf("%q: rules name %q, another guest's:\n%s", c.yml, not, text)
			}
		}
	}
}

// A guest with no address of its own names the values' default.
func TestGuestRulesNameTheDefaultAddress(t *testing.T) {
	t.Parallel()
	v, err := values.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if text := guestRulesOf(t, ""); v.Docker.PublishIP == "" || !strings.Contains(text, " "+v.Docker.PublishIP+".") {
		t.Errorf("rules lack the default address %q:\n%s", v.Docker.PublishIP, text)
	}
}

// The texts in testdata are ws-guest.md as a guest and the reviewer's guest get it at the default
// address. Vale reads them, as it reads no template.
func TestGuestRulesMatchTheirTexts(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ yml, text string }{
		{"", "ws-guest.md"},
		{"WS_REVIEW: {}\n", "ws-guest-review.md"},
	} {
		want, err := os.ReadFile(filepath.Join("testdata", c.text))
		if err != nil {
			t.Fatal(err)
		}
		if got := guestRulesOf(t, c.yml); got != string(want) {
			t.Errorf("testdata/%s differs from the file a guest gets, which is:\n%s", c.text, got)
		}
	}
}

// claude loads ws.md and ws-guest.md into each session of a guest, so the two keep to the cap.
// ws.md's last line names ws's repository, once a machine.
func TestGuestRulesKeepToTheCap(t *testing.T) {
	t.Parallel()
	shared := sharedRules(t)
	if last := shared[strings.LastIndex(strings.TrimSuffix(shared, "\n"), "\n")+1:]; !strings.Contains(last, "github.com/zadykian/ws") {
		t.Errorf("ws.md's last line %q, want ws's repository", last)
	}
	for _, yml := range []string{"", "WS_REVIEW: {}\n"} {
		if n := lines(shared) + lines(guestRulesOf(t, yml)); n > rulesCap {
			t.Errorf("%q: ws.md and ws-guest.md hold %d lines, want %d at most", yml, n, rulesCap)
		}
	}
}

// A fork's session loads the guest's two files, which its clone holds, and ws-fork.md, which the
// fork service pushes. The three keep to the cap.
func TestForkRulesKeepToTheCap(t *testing.T) {
	t.Parallel()
	fork, err := os.ReadFile(filepath.Join("..", "fork", "daemon", "ws-fork.md"))
	if err != nil {
		t.Fatal(err)
	}
	if first, _, _ := strings.Cut(string(fork), "\n"); first != rulesHeader {
		t.Errorf("ws-fork.md's first line %q, want %q", first, rulesHeader)
	}
	for _, yml := range []string{"", "WS_REVIEW: {}\n"} {
		if n := lines(sharedRules(t)) + lines(guestRulesOf(t, yml)) + lines(string(fork)); n > rulesCap {
			t.Errorf("%q: a fork's rules hold %d lines, want %d at most", yml, n, rulesCap)
		}
	}
}
