package rexmod_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/rexmod"
)

func TestLoadedHoldsTheLineAtTheTopAlone(t *testing.T) {
	t.Parallel()
	bind := "rex.bind(\"ctrl+cmd+n\", \"mine\")\n"
	for _, c := range []struct {
		text, why string
		want      bool
	}{
		{rexmod.Line + "\n\n" + bind, "", true},
		{"-- mine\n\n  " + rexmod.Line + "  \n" + bind, "", true},
		{bind, "", false},
		{"", "", false},
		{bind + rexmod.Line + "\n", "line 2 of init.lua", false},
		{rexmod.Line + "\n" + bind + rexmod.Line + "\n", "lines 1 and 3", false},
	} {
		got, err := rexmod.Loaded(c.text)
		if got != c.want || (err == nil) != (c.why == "") || err != nil && !strings.Contains(err.Error(), c.why) {
			t.Errorf("%q: Loaded = %v, %v; want %v and an error that names %q", c.text, got, err, c.want, c.why)
		}
	}
}
