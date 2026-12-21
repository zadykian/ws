package values

import "testing"

func TestErrorIn(t *testing.T) {
	t.Parallel()
	if got := (Error{Line: 2, Msg: "x"}).In("f"); got != "f, line 2: x" {
		t.Errorf("got %q", got)
	}
	if got := (Error{Msg: "x"}).In("f"); got != "f: x" {
		t.Errorf("got %q", got)
	}
}
