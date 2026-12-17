package main

import (
	"bytes"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// readList reads the list at path: a word or phrase a line. Each _ becomes a space before the
// trim, so that an entry of _ alone goes. Blank lines and lines starting with # are skipped.
func readList(path string) ([][]byte, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the list is the caller's to name
	if err != nil {
		return nil, err
	}
	var words [][]byte
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(strings.ReplaceAll(line, "_", " "))
		if line != "" && !strings.HasPrefix(line, "#") {
			words = append(words, fold([]byte(line)))
		}
	}
	return words, nil
}

// fold returns a copy of text in lower case, with each _ a space, at the same length. A
// character whose lower case takes another number of bytes stays, as does a byte that is not
// UTF-8. So an offset of the copy is one of text.
func fold(text []byte) []byte {
	out := make([]byte, 0, len(text))
	for i := 0; i < len(text); {
		b := text[i]
		if b < utf8.RuneSelf {
			switch {
			case b == '_':
				b = ' '
			case 'A' <= b && b <= 'Z':
				b += 'a' - 'A'
			}
			out = append(out, b)
			i++
			continue
		}
		r, size := utf8.DecodeRune(text[i:])
		if lower := unicode.ToLower(r); r != utf8.RuneError && utf8.RuneLen(lower) == size {
			out = utf8.AppendRune(out, lower)
		} else {
			out = append(out, text[i:i+size]...)
		}
		i += size
	}
	return out
}

// lines returns the numbers, from 1, of the lines of text that hold a word of words.
func lines(words [][]byte, text []byte) []int {
	if len(words) == 0 {
		return nil
	}
	var hits []int
	n := 0
	for line := range bytes.Lines(fold(text)) {
		n++
		if holds(words, bytes.TrimSuffix(line, []byte("\n"))) {
			hits = append(hits, n)
		}
	}
	return hits
}

// holds reports whether the folded line holds a word of words where no letter or digit touches
// it.
func holds(words [][]byte, line []byte) bool {
	for _, word := range words {
		for from := 0; from < len(line); {
			i := bytes.Index(line[from:], word)
			if i < 0 {
				break
			}
			start, end := from+i, from+i+len(word)
			before, _ := utf8.DecodeLastRune(line[:start])
			after, _ := utf8.DecodeRune(line[end:])
			if !wordRune(before) && !wordRune(after) {
				return true
			}
			from = start + 1
		}
	}
	return false
}

// wordRune reports whether r is a letter or a digit. The end of a line decodes as RuneError, as
// does a byte that is not UTF-8, and neither is one.
func wordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}
