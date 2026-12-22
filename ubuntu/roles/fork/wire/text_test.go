package wire

import "testing"

func TestPrintableMarksControlCharacters(t *testing.T) {
	t.Parallel()
	if got, want := Printable("a\x1b[2J\tb\nc\x00\u009bé"), "a?[2J?b?c??é"; got != want {
		t.Errorf("Printable = %q, want %q", got, want)
	}
}

func TestPrintableTextKeepsItsLines(t *testing.T) {
	t.Parallel()
	if got, want := PrintableText("a\x1b[2J\tb\r\nc\rd\n\u009bé\n"), "a?[2J\tb\nc?d\n?é\n"; got != want {
		t.Errorf("PrintableText = %q, want %q", got, want)
	}
}
