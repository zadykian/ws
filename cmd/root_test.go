package cmd

import (
	"strings"
	"testing"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	ubuntucli "github.com/zadykian/ws/ubuntu/cli"
)

func fakeProcess() cli.Env { return clitest.Env() }

// updateCmd returns ws update as the server has it.
func updateCmd(p cli.Env) *cobra.Command { return cli.Update(p, true, ubuntucli.UpdateSetups()) }

func runGroups(p cli.Env, args ...string) (status int, stdout, stderr string) {
	return clitest.Run(p, groups(p), "", args...)
}

func TestEveryCommandSetsArgs(t *testing.T) {
	t.Parallel()
	for _, root := range Roots(fakeProcess()) {
		cli.Walk(root, func(c *cobra.Command) {
			if c.Args == nil {
				t.Errorf("%s: Args is nil", c.CommandPath())
			}
		})
	}
}

// TestEveryHelpKeepsItsCaps holds the writing policy's caps of a command's help: a short help of
// one line, and a long help of 3 sentences at most. It caps the text and keeps no copy of it, as
// a copy would change with each edit of the help.
func TestEveryHelpKeepsItsCaps(t *testing.T) {
	t.Parallel()
	for _, root := range Roots(fakeProcess()) {
		cli.Walk(root, func(c *cobra.Command) {
			if short := strings.TrimSpace(c.Short); short == "" || strings.Contains(short, "\n") {
				t.Errorf("%s: short help %q is not one line", c.CommandPath(), c.Short)
			}
			if n := sentences(c.Long); n > 3 {
				t.Errorf("%s: long help has %d sentences, over 3", c.CommandPath(), n)
			}
		})
	}
}

// sentences counts the sentences of text: each ends at a period, a question mark or an
// exclamation mark before a space or the end, outside a code span. A last one may end in none.
func sentences(text string) int {
	n, open, words := 0, false, false
	runes := []rune(strings.TrimSpace(text))
	for i, r := range runes {
		switch {
		case r == '`':
			open = !open
		case open:
		case strings.ContainsRune(".?!", r) && (i+1 == len(runes) || unicode.IsSpace(runes[i+1])):
			n, words = n+1, false
			continue
		}
		if !unicode.IsSpace(r) {
			words = true
		}
	}
	if words {
		n++
	}
	return n
}

func TestSentencesEndAtAStopOutsideCode(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{
		"":                                  0,
		"Run it.":                           1,
		"Run it. Then confirm":              2,
		"Is it set? Run `ws a. b`. Done!\n": 3,
		"Read /etc/ws/values.yml first.":    1,
	} {
		if got := sentences(text); got != want {
			t.Errorf("sentences(%q) = %d, want %d", text, got, want)
		}
	}
}

// TestNoApplyOrState checks that mise's bootstrap and its plan stand alone: no command of either
// side reports the machine, or applies its units outside mise. Only ws update replaces ws.
func TestNoApplyOrState(t *testing.T) {
	t.Parallel()
	p := fakeProcess()
	cli.Walk(cli.Root(p, macosCmd(p), ubuntuCmd(p), unitCmd(p), updateCmd(p)), func(c *cobra.Command) {
		gone := c.Name() == "apply" || c.Name() == "state" || c.Name() == "update"
		if gone && c.CommandPath() != "ws update" {
			t.Errorf("%s is a command", c.CommandPath())
		}
	})
}
