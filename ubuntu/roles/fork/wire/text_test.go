package wire

import "testing"

func TestPrintableMarksControlCharacters(t *testing.T) {
	t.Parallel()
	if got, want := Printable("a\x1b[2J\tb\nc\x00\u009bé"), "a?[2J?b?c??é"; got != want {
		t.Errorf("Printable = %q, want %q", got, want)
	}
}
