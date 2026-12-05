package clitest

import (
	"testing"

	"github.com/zadykian/ws/engine/cli"
)

// TestWithEnvLooksUpTheMap holds a variable set empty apart from one unset, as ikeward's check
// tells a run with the secrets from one without them.
func TestWithEnvLooksUpTheMap(t *testing.T) {
	if v, ok := Env().LookupEnv("A"); v != "" || ok {
		t.Errorf("Env's lookup of A = %q, %v; want unset", v, ok)
	}
	e := WithEnv(Env(), map[string]string{"A": "", "B": "b"})
	for _, c := range []struct {
		name, value string
		set         bool
	}{{"A", "", true}, {"B", "b", true}, {"C", "", false}} {
		if v, ok := e.LookupEnv(c.name); v != c.value || ok != c.set {
			t.Errorf("lookup of %s = %q, %v; want %q, %v", c.name, v, ok, c.value, c.set)
		}
	}
	if got := e.Getenv("B"); got != "b" {
		t.Errorf("Getenv(B) = %q, want b", got)
	}
}

func TestConsoleCountsModes(t *testing.T) {
	var c cli.Console = &Console{Terminal: true, Rows: 2, Cols: 3}
	restore, _ := c.Raw()
	if raws, restores := c.(*Console).Modes(); raws != 1 || restores != 0 {
		t.Errorf("modes %d %d", raws, restores)
	}
	_ = restore()
	if rows, cols, _ := c.Size(); !c.IsTerminal() || rows != 2 || cols != 3 {
		t.Errorf("size %d %d", rows, cols)
	}
	if _, restores := c.(*Console).Modes(); restores != 1 {
		t.Errorf("restores %d", restores)
	}
}
