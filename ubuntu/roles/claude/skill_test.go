package claude_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

// A fork inherits the skill by its clone, and claude offers it by its description.
func TestForkSkillIsTheRolesFile(t *testing.T) {
	t.Parallel()
	m, us, _ := guest(t, "")
	rolestest.Apply(t, rolestest.Unit(t, us, "file/claude-skill-fork"))
	want, err := os.ReadFile(filepath.Join("files", "skill-fork.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Files["/root/.claude/skills/fork/SKILL.md"]; string(got) != string(want) {
		t.Errorf("skill = %q, want the role's file", got)
	}
	if mode := m.Modes["/root/.claude/skills/fork/SKILL.md"]; mode != 0o644 {
		t.Errorf("mode = %o, want 644", mode)
	}
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/claude-skill-fork")); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// claude reads frontmatter where --- is the first line, and cuts a description at 1,536
// characters and a skill's text at 500 lines. A skill that ws starts by its name alone is closed
// to the model's own choice.
func TestSkillsFrontmatter(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		file, name string
		byName     bool
	}{{"skill-fork.md", "fork", false}, {"skill-review-round.md", "review-round", true},
		{"skill-review-ask.md", "review-ask", false}} {
		text, err := os.ReadFile(filepath.Join("files", c.file))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(text), "\n")
		if len(lines) > 500 {
			t.Errorf("%s: %d lines, want 500 at most", c.file, len(lines))
		}
		end := slices.Index(lines[1:], "---") + 1
		if lines[0] != "---" || end < 1 {
			t.Fatalf("%s: lines %q do not open and close a frontmatter", c.file, lines[:2])
		}
		if !strings.Contains(lines[1], "Written by github.com/zadykian/ws") {
			t.Errorf("%s: line 2 = %q, want ws's mark", c.file, lines[1])
		}
		front := lines[1:end]
		if !slices.Contains(front, "name: "+c.name) {
			t.Errorf("%s: frontmatter %q lacks name: %s", c.file, front, c.name)
		}
		if got := slices.Contains(front, "disable-model-invocation: true"); got != c.byName {
			t.Errorf("%s: closed to the model = %t, want %t", c.file, got, c.byName)
		}
		i := slices.IndexFunc(front, func(l string) bool { return strings.HasPrefix(l, "description: ") })
		if i < 0 {
			t.Fatalf("%s: frontmatter %q lacks a description", c.file, front)
		}
		if n := len(strings.TrimPrefix(front[i], "description: ")); n < 1 || n > 1536 {
			t.Errorf("%s: description is %d characters, want 1 to 1536", c.file, n)
		}
	}
}

// The reviewer guest, whose own values take WS_REVIEW, holds [R]'s skill, and its forks inherit it
// by their clone.
func TestReviewSkillIsTheReviewerGuests(t *testing.T) {
	t.Parallel()
	m, us, _ := guest(t, "WS_REVIEW: {}\n")
	rolestest.Apply(t, rolestest.Unit(t, us, "file/claude-skill-review-round"))
	want, err := os.ReadFile(filepath.Join("files", "skill-review-round.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Files["/root/.claude/skills/review-round/SKILL.md"]; string(got) != string(want) {
		t.Errorf("skill = %q, want the role's file", got)
	}
	if mode := m.Modes["/root/.claude/skills/review-round/SKILL.md"]; mode != 0o644 {
		t.Errorf("mode = %o, want 644", mode)
	}
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/claude-skill-review-round")); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// Any other guest plans nothing: [R]'s skill is no skill of an author's session.
func TestReviewSkillPlansNothingWithoutWSReview(t *testing.T) {
	t.Parallel()
	for _, yml := range []string{"", "WS_REVIEW:\n"} {
		m, us, out := guest(t, yml)
		if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/claude-skill-review-round")); got != nil {
			t.Errorf("%q: plan = %q, want none", yml, got)
		}
		if _, ok := m.Files["/root/.claude/skills/review-round/SKILL.md"]; ok {
			t.Errorf("%q: the skill is written", yml)
		}
		if !slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "off on this machine") }) {
			t.Errorf("%q: out %q, want the unit off", yml, out.Lines)
		}
	}
}

// Every guest but the reviewer holds [A]'s skill, and its forks inherit it by their clone.
func TestReviewAskSkillIsEveryGuestsButTheReviewers(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile(filepath.Join("files", "skill-review-ask.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, yml := range []string{"", "WS_REVIEW:\n"} {
		m, us, _ := guest(t, yml)
		rolestest.Apply(t, rolestest.Unit(t, us, "file/claude-skill-review-ask"))
		if got := m.Files["/root/.claude/skills/review-ask/SKILL.md"]; string(got) != string(want) {
			t.Errorf("%q: skill = %q, want the role's file", yml, got)
		}
		if mode := m.Modes["/root/.claude/skills/review-ask/SKILL.md"]; mode != 0o644 {
			t.Errorf("%q: mode = %o, want 644", yml, mode)
		}
		if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/claude-skill-review-ask")); got != nil {
			t.Errorf("%q: second plan = %q, want none", yml, got)
		}
	}
}

// The reviewer guest plans nothing: its forks would ask the service for a round, which refuses them.
func TestReviewAskSkillPlansNothingInTheReviewer(t *testing.T) {
	t.Parallel()
	m, us, out := guest(t, "WS_REVIEW: {}\n")
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/claude-skill-review-ask")); got != nil {
		t.Errorf("plan = %q, want none", got)
	}
	if _, ok := m.Files["/root/.claude/skills/review-ask/SKILL.md"]; ok {
		t.Error("the skill is written")
	}
	if !slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "off on this machine") }) {
		t.Errorf("out %q, want the unit off", out.Lines)
	}
}

// The host holds no session of [R]'s: a side loads the roles that hold its mise file alone
// (enginecli.SideRoles), and claude holds the guest's.
func TestReviewSkillIsNoUnitOfTheHost(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("mise.host.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat mise.host.toml = %v, want none, so that the host loads no unit of claude's", err)
	}
}

// A link on the way, as under /root/.claude/skills, is refused: the skill is a file of root's.
func TestForkSkillRefusesALink(t *testing.T) {
	t.Parallel()
	m, us, _ := guest(t, "")
	m.Links["/root/.claude/skills"] = "/srv/target"
	u := rolestest.Unit(t, us, "file/claude-skill-fork")
	p, err := u.Step.Plan(t.Context())
	if err == nil {
		err = u.Step.Apply(t.Context(), p)
	}
	if err == nil || !strings.Contains(err.Error(), "/root/.claude/skills is a link to /srv/target") {
		t.Errorf("run = %v, want the link refused", err)
	}
}
