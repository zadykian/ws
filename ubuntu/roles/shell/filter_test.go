package shell_test

import (
	"fmt"
	"os"
	"regexp"
	"regexp/syntax"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// blockedValues returns the collector's redaction patterns, each a line of its list.
func blockedValues(t *testing.T) []string {
	text, err := os.ReadFile("../otelcol/files/config.yaml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	_, list, ok := strings.Cut(string(text), "\n    blocked_values:\n")
	if !ok {
		t.Fatal("the collector's config holds no blocked_values")
	}
	var res []string
	for line := range strings.Lines(list) {
		value, ok := strings.CutPrefix(line, "      - '")
		if !ok {
			break
		}
		res = append(res, strings.TrimSuffix(strings.TrimSpace(value), "'"))
	}
	return res
}

// samples returns strings that re matches, the shortest first. Each other sample takes one rune of
// a class or one branch of an alternation, and the shortest's text elsewhere.
func samples(re *syntax.Regexp) ([]string, error) {
	switch re.Op {
	case syntax.OpLiteral:
		return []string{string(re.Rune)}, nil
	case syntax.OpCharClass:
		var res []string
		for i := 0; i+1 < len(re.Rune); i += 2 {
			if len(res)+int(re.Rune[i+1]-re.Rune[i]) > 256 {
				return nil, fmt.Errorf("%s spans more than 256 runes", re)
			}
			for r := re.Rune[i]; r <= re.Rune[i+1]; r++ {
				res = append(res, string(r))
			}
		}
		if len(res) == 0 {
			return nil, fmt.Errorf("%s matches no rune", re)
		}
		return res, nil
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return []string{"a"}, nil
	case syntax.OpCapture:
		return samples(re.Sub[0])
	case syntax.OpAlternate:
		var res []string
		for _, sub := range re.Sub {
			s, err := samples(sub)
			if err != nil {
				return nil, err
			}
			res = append(res, s...)
		}
		return res, nil
	case syntax.OpConcat:
		parts := make([][]string, len(re.Sub))
		short := ""
		for i, sub := range re.Sub {
			s, err := samples(sub)
			if err != nil {
				return nil, err
			}
			parts[i], short = s, short+s[0]
		}
		res := []string{short}
		for i, part := range parts {
			for _, s := range part[1:] {
				var b strings.Builder
				for j := range parts {
					if j == i {
						b.WriteString(s)
					} else {
						b.WriteString(parts[j][0])
					}
				}
				res = append(res, b.String())
			}
		}
		return res, nil
	case syntax.OpStar, syntax.OpPlus, syntax.OpQuest, syntax.OpRepeat:
		least := 0
		switch re.Op {
		case syntax.OpPlus:
			least = 1
		case syntax.OpRepeat:
			least = re.Min
		}
		sub, err := samples(re.Sub[0])
		if err != nil {
			return nil, err
		}
		res := []string{strings.Repeat(sub[0], least)}
		for _, s := range sub {
			res = append(res, strings.Repeat(s, max(least, 1)))
		}
		return res, nil
	case syntax.OpEmptyMatch, syntax.OpBeginText, syntax.OpEndText, syntax.OpBeginLine, syntax.OpEndLine:
		return []string{""}, nil
	}
	return nil, fmt.Errorf("%s: no samples for its operator %v", re, re.Op)
}

// atuin's history_filter keeps out of the history each shape that the collector redacts from the
// logs. Each sample of the collector's patterns meets a filter, and each filter a sample, so a
// pattern added, widened or dropped fails until the other list follows.
func TestAtuinFiltersTheCollectorsTokens(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("files/atuin.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		HistoryFilter []string `toml:"history_filter"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	var filters []*regexp.Regexp
	for _, f := range c.HistoryFilter {
		filters = append(filters, regexp.MustCompile(f))
	}
	matched := func(res []*regexp.Regexp, s string) bool {
		for _, re := range res {
			if re.MatchString(s) {
				return true
			}
		}
		return false
	}
	var all []string
	for _, pattern := range blockedValues(t) {
		parsed, err := syntax.Parse(pattern, syntax.Perl)
		if err != nil {
			t.Fatal(err)
		}
		got, err := samples(parsed)
		if err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(pattern)
		for _, s := range got {
			if !re.MatchString(s) {
				t.Errorf("the collector's %q does not match its own sample %.12q", pattern, s)
			}
			if !matched(filters, "echo "+s+" >/dev/null") {
				t.Errorf("no history_filter matches %.12q, a sample of the collector's %q", s, pattern)
			}
		}
		all = append(all, got...)
	}
	if len(all) == 0 {
		t.Fatal("the collector's patterns gave no sample")
	}
	for _, f := range filters {
		if !matched([]*regexp.Regexp{f}, strings.Join(all, "\n")) {
			t.Errorf("history_filter %q matches no shape of the collector's", f)
		}
	}
	const sum = "sha256sum: 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	if matched(filters, sum) {
		t.Errorf("a history_filter drops %q, which holds no token", sum)
	}
}
