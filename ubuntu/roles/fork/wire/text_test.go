package wire

import "testing"

// Each control character of a guest's text, the tab and the newline too, shows as one ?, and the
// rest stays.
func TestPrintableMarksControlCharacters(t *testing.T) {
	if got, want := Printable("a\x1b[2J\tb\nc\x00\u009bé"), "a?[2J?b?c??é"; got != want {
		t.Errorf("Printable = %q, want %q", got, want)
	}
}
