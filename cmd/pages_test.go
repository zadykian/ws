package cmd

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// guidePages are the pages whose steps a person types: the README's new server, and the runbooks
// with the pages beside them.
var guidePages = []string{
	"../README.md", "../ubuntu/runbook.md", "../ubuntu/bare-metal.md", "../macos/runbook.md", "../macos/lost-yubikey.md",
	"../macos/values/README.md",
}

// fence opens or closes a fenced block of Markdown, indented in a list item or not.
var fence = regexp.MustCompile("(?m)^[ \t]*```")

// codeSpan is a code span of Markdown, which may wrap onto the next line.
var codeSpan = regexp.MustCompile("`([^`]+)`")

// pageCommands returns each ws command of a Markdown text, split into words: a code span that
// opens with ws, and a line of a fenced block that does.
func pageCommands(text string) [][]string {
	var commands [][]string
	add := func(line string) {
		if words := strings.Fields(line); len(words) > 1 && words[0] == "ws" {
			commands = append(commands, words[1:])
		}
	}
	for i, part := range fence.Split(text, -1) {
		if i%2 == 1 {
			for line := range strings.Lines(part) {
				add(line)
			}
			continue
		}
		for _, m := range codeSpan.FindAllStringSubmatch(part, -1) {
			add(m[1])
		}
	}
	return commands
}

// pageCommandFails returns why words, a page's command after ws, holds in none of roots, or "".
// The why is that of a root that holds the command's group, as ws ubuntu's on Linux.
func pageCommandFails(roots []*cobra.Command, words []string) string {
	why := "no command of the tree"
	for _, root := range roots {
		switch found, _, err := root.Find(words[:1]); {
		case holds(root, words) == "":
			return ""
		case err == nil && found != root:
			why = holds(root, words)
		}
	}
	return why
}

// holds returns why words is no command of root with its flags and arguments, or "". A word in
// capitals, as NAME, stands for an argument or a flag's value, and counts as one.
func holds(root *cobra.Command, words []string) string {
	if why := resolves(root, words); why != "" {
		return why
	}
	found, rest, _ := root.Find(words)
	var args []string
	for i := 0; i < len(rest); i++ {
		word := rest[i]
		if !strings.HasPrefix(word, "-") {
			args = append(args, word)
			continue
		}
		name, value, inline := strings.Cut(strings.TrimLeft(word, "-"), "=")
		flag := lookup(found, name, !strings.HasPrefix(word, "--"))
		switch {
		case flag == nil:
			return fmt.Sprintf("%s is no flag of %s", word, found.CommandPath())
		case flag.Value.Type() != "bool" && !inline && i+1 == len(rest):
			return fmt.Sprintf("%s takes a value", word)
		case flag.Value.Type() != "bool" && !inline:
			i++
		case inline && value == "":
			return fmt.Sprintf("%s takes no empty value", word)
		}
	}
	if err := found.ValidateArgs(args); err != nil {
		return err.Error()
	}
	return ""
}

// lookup returns c's flag called name, its own or a parent's persistent one, by its shorthand
// where short holds, or nil.
func lookup(c *cobra.Command, name string, short bool) *pflag.Flag {
	for _, set := range []*pflag.FlagSet{c.Flags(), c.InheritedFlags()} {
		if short && len(name) == 1 {
			if f := set.ShorthandLookup(name); f != nil {
				return f
			}
		} else if f := set.Lookup(name); f != nil {
			return f
		}
	}
	return nil
}

// TestPagesRunCommandsThatExist finds each ws command of the README and the runbooks in the tree
// of commands, with its flags and its count of arguments. So a renamed command or flag leaves no
// step wrong. A flag outside a ws command, as fnox's, is no ws one.
func TestPagesRunCommandsThatExist(t *testing.T) {
	t.Parallel()
	roots := Roots(fakeProcess())
	for _, page := range guidePages {
		text, err := os.ReadFile(page) //nolint:gosec // the pages of this tree
		if err != nil {
			t.Fatal(err)
		}
		commands := pageCommands(string(text))
		if len(commands) == 0 {
			t.Errorf("%s: no ws command found: the pattern reads none", page)
		}
		for _, words := range commands {
			if why := pageCommandFails(roots, words); why != "" {
				t.Errorf("%s: ws %s: %s", page, strings.Join(words, " "), why)
			}
		}
	}
}

func TestPageCommandsReadSpansAndBlocks(t *testing.T) {
	t.Parallel()
	text := "Run `ws macos servers enroll --server\n   NAME`, then `ssh NAME` and `ws`.\n\n" +
		"   ```sh\n   ws ubuntu host setup --plan\n   ssh host.NAME\n   ```\n\nAnd `ws unit list`.\n"
	want := [][]string{
		{"macos", "servers", "enroll", "--server", "NAME"},
		{"ubuntu", "host", "setup", "--plan"},
		{"unit", "list"},
	}
	if got := pageCommands(text); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("pageCommands = %q, want %q", got, want)
	}
}

func TestPageCommandFailsOnWhatTheTreeLacks(t *testing.T) {
	t.Parallel()
	roots := Roots(fakeProcess())
	for line, fails := range map[string]bool{
		"macos servers add NAME --target cloud --address ADDRESS --pool-source DEV": false,
		"macos secrets add HOST --address ADDRESS --port PORT":                      false,
		"macos servers enroll --server NAME":                                        false,
		"ubuntu host setup --secrets --plan":                                        false,
		"update --version X.Y.Z":                                                    false,
		"ubuntu host values set KEY VALUE":                                          false,
		"macos servers add NAME --rewrite --volume=/Volumes/CIDATA":                 false,
		"macos servers join NAME":                                                   true,
		"macos servers add NAME --pool PATH":                                        true,
		"macos servers add":                                                         true,
		"macos servers enroll NAME":                                                 true,
		"macos servers add NAME --volume":                                           true,
		"ubuntu host setup -z":                                                      true,
	} {
		if why := pageCommandFails(roots, strings.Fields(line)); (why != "") != fails {
			t.Errorf("ws %s: fails %q, want a failure %v", line, why, fails)
		}
	}
}
