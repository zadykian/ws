package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// sentencesCheck names the finding of an error's text over one sentence, its fix aside.
const sentencesCheck = "ws.ErrorSentences"

// errorParts returns the operands that + joins into the text of an errors.New or fmt.Errorf call.
// It returns nil for another call, and for a text with no string literal. The check reads no
// errors.New(strings.Join(...)), no template's fail and no Errorf of another package, such as
// the fans' missing.Errorf.
func errorParts(call *ast.CallExpr) []ast.Expr {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) == 0 {
		return nil
	}
	if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name+"."+sel.Sel.Name != "errors.New" && pkg.Name+"."+sel.Sel.Name != "fmt.Errorf" {
		return nil
	}
	var parts []ast.Expr
	var walk func(ast.Expr)
	walk = func(e ast.Expr) {
		if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD {
			walk(b.X)
			walk(b.Y)
		} else {
			parts = append(parts, e)
		}
	}
	walk(ast.Unparen(call.Args[0]))
	for _, p := range parts {
		if lit, ok := p.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			return parts
		}
	}
	return nil
}

// escape matches an escape of an interpreted string literal's source.
var escape = regexp.MustCompile(`\\(?:[0-7]{3}|x[0-9a-fA-F]{2}|u[0-9a-fA-F]{4}|U[0-9a-fA-F]{8}|.)`)

// addError mirrors an error's text as a paragraph: a line for each line of its string literals,
// with its origin. An escape becomes as many runes, of spaces and the quote it escapes, so that
// each column keeps its source's. lines holds the source's lines.
func (m *mirror) addError(fset *token.FileSet, lines []string, parts []ast.Expr) {
	m.gap()
	for _, p := range parts {
		lit, ok := p.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		pos := at(fset, lines, lit)
		col := pos.col + 1
		body := lit.Value[1 : len(lit.Value)-1]
		if lit.Value[0] == '"' {
			body = escape.ReplaceAllStringFunc(body, func(e string) string {
				if e == `\"` || e == `\\` {
					return " " + e[1:]
				}
				return strings.Repeat(" ", utf8.RuneCountInString(e))
			})
		}
		for i, line := range strings.Split(body, "\n") {
			if i > 0 {
				col = 1
			}
			// A line that starts a paragraph indented by four spaces would be code to Vale.
			text := strings.TrimLeft(line, " \t")
			if indent := utf8.RuneCountInString(line) - utf8.RuneCountInString(text); strings.TrimSpace(text) != "" {
				m.add(strings.TrimRight(text, " \t"), origin{pos.line + i, col + indent})
			}
		}
	}
}

// errorText returns an error's text as it runs, with %v for each operand that is no literal.
func errorText(parts []ast.Expr) string {
	var b strings.Builder
	for _, p := range parts {
		lit, ok := p.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			b.WriteString("%v")
			continue
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			s = lit.Value
		}
		b.WriteString(s)
	}
	return b.String()
}

var (
	// sentenceEnd matches the end of a sentence: a full stop, a question or an exclamation mark,
	// though not an ellipsis's, and the space after it.
	sentenceEnd = regexp.MustCompile(`(?:^|[^.\s])[.!?](?:\s+|$)`)
	// verb matches a verb of fmt, such as %s or %-8.2f, which fills a text at run time.
	verb = regexp.MustCompile(`%[-+# 0-9.*\[\]]*[a-zA-Z%]`)
	// fix matches the sentence that fixes an error: one that runs, sets or passes something.
	fix = regexp.MustCompile(`^(?i:run|set|pass)\b`)
)

// sentences counts an error's sentences. It skips those that a verb alone fills at run time, so a
// hint passed through %s counts none, and the last of the rest where fix matches it. A line break
// ends no sentence.
func sentences(text string) int {
	var kept []string
	start := 0
	ends := sentenceEnd.FindAllStringIndex(text, -1)
	ends = append(ends, []int{len(text), len(text)})
	for _, end := range ends {
		s := strings.TrimSpace(text[start:min(end[0]+1, len(text))])
		start = end[1]
		if strings.Trim(verb.ReplaceAllString(s, ""), " \t\n.,;:!?") != "" {
			kept = append(kept, s)
		}
	}
	if len(kept) > 1 && fix.MatchString(kept[len(kept)-1]) {
		return len(kept) - 1
	}
	return len(kept)
}

// errorFinding returns the finding of an error's text over one sentence, at its first literal, or
// false where it holds one or none.
func errorFinding(fset *token.FileSet, lines []string, parts []ast.Expr) (finding, bool) {
	n := sentences(errorText(parts))
	if n <= 1 {
		return finding{}, false
	}
	for _, p := range parts {
		if lit, ok := p.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			o := at(fset, lines, lit)
			return finding{check: sentencesCheck, line: o.line, col: o.col,
				message: fmt.Sprintf("An error's text holds %d sentences, its fix aside: keep it to one.", n)}, true
		}
	}
	return finding{}, false
}

// at returns the line and the rune column of a literal's opening quote. lines holds the source's
// lines.
func at(fset *token.FileSet, lines []string, lit *ast.BasicLit) origin {
	p := fset.Position(lit.Pos())
	return origin{p.Line, utf8.RuneCountInString(lines[p.Line-1][:p.Column-1]) + 1}
}
