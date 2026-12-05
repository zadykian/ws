package claude_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A fork inherits the skill by its clone, and claude offers it by its description.
func TestForkSkillIsTheRolesFile(t *testing.T) {
	m, e := machine(t)
	apply(t, unit(t, e, "file/claude-skill-fork"))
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
	if got := changes(t, unit(t, e, "file/claude-skill-fork")); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// claude reads frontmatter where --- is the first line, and cuts a description at 1,536
// characters and a skill's text at 500 lines.
func TestForkSkillFrontmatter(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("files", "skill-fork.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(text), "\n")
	if len(lines) > 500 {
		t.Errorf("%d lines, want 500 at most", len(lines))
	}
	end := slices.Index(lines[1:], "---") + 1
	if lines[0] != "---" || end < 1 {
		t.Fatalf("lines %q do not open and close a frontmatter", lines[:2])
	}
	if !strings.Contains(lines[1], "Written by github.com/zadykian/ws") {
		t.Errorf("line 2 = %q, want ws's mark", lines[1])
	}
	front := lines[1:end]
	if !slices.Contains(front, "name: fork") {
		t.Errorf("frontmatter %q lacks name: fork", front)
	}
	i := slices.IndexFunc(front, func(l string) bool { return strings.HasPrefix(l, "description: ") })
	if i < 0 {
		t.Fatalf("frontmatter %q lacks a description", front)
	}
	if n := len(strings.TrimPrefix(front[i], "description: ")); n < 1 || n > 1536 {
		t.Errorf("description is %d characters, want 1 to 1536", n)
	}
}

// A link on the way, as under /root/.claude/skills, is refused: the skill is a file of root's.
func TestForkSkillRefusesALink(t *testing.T) {
	m, e := machine(t)
	m.Links["/root/.claude/skills"] = "/srv/target"
	u := unit(t, e, "file/claude-skill-fork")
	p, err := u.Step.Plan(t.Context())
	if err == nil {
		err = u.Step.Apply(t.Context(), p)
	}
	if err == nil || !strings.Contains(err.Error(), "/root/.claude/skills is a link to /srv/target") {
		t.Errorf("run = %v, want the link refused", err)
	}
}
