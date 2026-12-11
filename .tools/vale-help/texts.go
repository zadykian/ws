package main

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/zadykian/ws/engine/cli"
)

// A text is one field of a command's help.
type text struct{ command, field, body string }

// texts returns the help of each command below the roots: its short help, its long help and the
// usage of each flag it defines. A text that two roots share comes once, and an empty one never.
func texts(roots []*cobra.Command) []text {
	var all []text
	seen := map[text]bool{}
	add := func(t text) {
		if strings.TrimSpace(t.body) != "" && !seen[t] {
			seen[t] = true
			all = append(all, t)
		}
	}
	for _, root := range roots {
		cli.Walk(root, func(c *cobra.Command) {
			add(text{c.CommandPath(), "short help", c.Short})
			add(text{c.CommandPath(), "long help", c.Long})
			c.LocalFlags().VisitAll(func(f *pflag.Flag) {
				add(text{c.CommandPath(), "--" + f.Name + "'s usage", f.Usage})
			})
		})
	}
	return all
}
