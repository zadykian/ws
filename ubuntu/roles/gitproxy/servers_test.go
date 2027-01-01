package gitproxy

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

// settle plans rs whole, as a run does, applies the plan, and gives the changes' headlines.
func settle(rs []resource.Resource) ([]string, error) {
	g := resource.Group{Parts: rs}
	p, err := g.Plan(context.Background())
	if err != nil {
		return nil, err
	}
	var got []string
	for _, c := range p.Changes {
		got = append(got, step.Headline(c))
	}
	return got, g.Apply(context.Background(), p)
}

func TestServersWritesNoToken(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	tokens := "[\"https://git.example.org/group\"]\ntoken = \"made-up-a\"\nusername = \"me\"\n" //nolint:gosec // G101: a made-up value of a test
	for _, tc := range []struct {
		name   string
		tokens string
		held   bool
		want   []string
	}{
		{"no task", tokens, false, nil},
		{"tokens", tokens, true, []string{"create directory", "create " + values.GitServersFile}},
		{"a second run", tokens, true, nil},
		{"empty", "", true, []string{"remove " + values.GitServersFile}},
	} {
		rs, err := Servers(m, tc.tokens, tc.held)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got, err := settle(rs)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		heads := slicesCut(got)
		if !slices.Equal(heads, tc.want) {
			t.Errorf("%s: plan %q, want %q", tc.name, got, tc.want)
		}
		if tc.name == "tokens" {
			text := string(m.Files[values.GitServersFile])
			want := "[[server]]\nurl = 'https://git.example.org/group'\nkey = 'git.example.org_group'\nusername = 'me'\n"
			if !strings.HasSuffix(text, want) || strings.Contains(text, "made-up") || m.Modes[values.GitServersFile] != 0o644 {
				t.Errorf("%s = %q, mode %o; want %q, 0644", values.GitServersFile, text, m.Modes[values.GitServersFile], want)
			}
		}
	}
	if _, err := Servers(m, "[\"http://a.example\"]\ntoken = \"made-up\"\n", true); err == nil || strings.Contains(err.Error(), "made-up") {
		t.Errorf("a plain URL = %v, want an error with no value", err)
	}
}

// slicesCut keeps each headline's words up to its path.
func slicesCut(lines []string) []string {
	var out []string
	for _, l := range lines {
		f := strings.Fields(l)
		out = append(out, strings.Join(f[:min(2, len(f))], " "))
	}
	return out
}
