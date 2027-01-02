package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

const (
	// StateFile holds the pairs of the verdict that the bot last heard, a line each. Its absence is
	// a verdict that passes, so a new host that passes sends nothing.
	StateFile = "/var/lib/ws/notify/verdict"
	// NoReport is the fault of a doctor's run that gave no report that parses.
	NoReport = "no report"
	// miseFault is the name of an error of mise's own.
	miseFault = "mise"
)

// Fault is one line of the doctor's verdict: a check that failed or timed out, by its name and its
// hint, or an error of mise's, named mise.
type Fault struct {
	Name, Hint string
	// Subjects name what the check found at fault, where it covers several parts.
	Subjects []string
}

// Verdict reads the faults of mise's doctor's JSON, sorted by name. A blocked check is left out,
// as the report lists the check that blocks it. Output that does not parse, or names no
// check and no error, gives the one fault NoReport, and so does an exit that is not 0 with no fault.
// checked is false where no check ran.
func Verdict(report []byte, code int) (faults []Fault, checked bool) {
	var r struct {
		Errors []string `json:"errors"`
		Checks []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
			Hint   string `json:"hint"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(report, &r); err != nil || len(r.Checks)+len(r.Errors) == 0 {
		return []Fault{{Name: NoReport}}, false
	}
	for _, c := range r.Checks {
		if c.Status == "fail" || c.Status == "error" {
			faults = append(faults, Fault{Name: c.Name, Hint: c.Hint})
		}
	}
	for _, e := range r.Errors {
		faults = append(faults, Fault{Name: miseFault, Hint: e})
	}
	if len(faults) == 0 && code != 0 {
		return []Fault{{Name: NoReport}}, false
	}
	slices.SortStableFunc(faults, func(a, b Fault) int { return strings.Compare(a.Name, b.Name) })
	return faults, len(r.Checks) > 0
}

// Names returns the faults' names, each once, as the journal's line gives them.
func Names(faults []Fault) []string {
	var names []string
	for _, f := range faults {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Pair is a failed check with one of its subjects, or with none.
type Pair struct{ Name, Subject string }

// String is the pair's line of StateFile.
func (p Pair) String() string {
	if p.Subject == "" {
		return p.Name
	}
	return p.Name + " (" + p.Subject + ")"
}

// pairs are the faults' pairs, each once, sorted.
func pairs(faults []Fault) []Pair {
	var all []Pair
	for _, f := range faults {
		if len(f.Subjects) == 0 {
			all = append(all, Pair{Name: f.Name})
		}
		for _, s := range f.Subjects {
			all = append(all, Pair{f.Name, s})
		}
	}
	return sorted(all)
}

// sorted returns the pairs by their lines, each once.
func sorted(all []Pair) []Pair {
	slices.SortFunc(all, func(a, b Pair) int { return strings.Compare(a.String(), b.String()) })
	return slices.Compact(all)
}

// Change is what a verdict adds to the last one that the bot heard, and what of that one ended.
// Stand is all that stands now, which Keep writes.
type Change struct{ New, Ended, Stand []Pair }

// Changed compares the faults with StateFile. A hint's change alone is none. Where no check ran, no
// fault of a check has ended, so each stays in Stand.
func Changed(m effect.Machine, faults []Fault, checked bool) (Change, error) {
	text, err := m.ReadFile(StateFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Change{}, err
	}
	var kept []Pair
	for line := range strings.Lines(string(text)) {
		name, subject, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " (")
		kept = append(kept, Pair{name, strings.TrimSuffix(subject, ")")})
	}
	now := pairs(faults)
	if !checked {
		for _, p := range kept {
			if p.Name != NoReport && p.Name != miseFault {
				now = append(now, p)
			}
		}
		now = sorted(now)
	}
	return Change{New: without(now, kept), Ended: without(kept, now), Stand: now}, nil
}

// None reports whether the bot has heard the verdict.
func (c Change) None() bool { return len(c.New) == 0 && len(c.Ended) == 0 }

// without returns the pairs that others lacks.
func without(all, others []Pair) []Pair {
	return slices.DeleteFunc(slices.Clone(all), func(p Pair) bool { return slices.Contains(others, p) })
}

// The bounds of a message alone, so that it holds every check under Telegram's cap. The comparison
// has none, as it would hide a fault past it.
const (
	maxShown   = 3
	maxSubject = 64
)

// Message is the text that the bot sends for the verdict. Where the last one failed too, it opens
// with the change. After a pass all is new, so no line says it.
func Message(faults []Fault, c Change) string {
	if len(faults) == 0 {
		return "the doctor passes again"
	}
	var lines []string
	if len(c.Ended) > 0 || len(c.New) < len(c.Stand) {
		if len(c.New) > 0 {
			lines = append(lines, "new: "+joined(c.New))
		}
		if len(c.Ended) > 0 {
			lines = append(lines, "ended: "+joined(c.Ended))
		}
	}
	lines = append(lines, "the doctor fails:")
	for _, f := range faults {
		line := "- " + f.Name
		if len(f.Subjects) > 0 {
			var subjects []string
			for _, s := range f.Subjects {
				subjects = append(subjects, cut(s, maxSubject))
			}
			line += " (" + some(subjects, "; ") + ")"
		}
		if f.Hint != "" {
			line += ": " + f.Hint
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// joined names the first pairs, each with its subject cut, and counts the rest.
func joined(all []Pair) string {
	var texts []string
	for _, p := range all {
		texts = append(texts, Pair{p.Name, cut(p.Subject, maxSubject)}.String())
	}
	return some(texts, ", ")
}

// some joins the first maxShown texts, and counts the rest.
func some(texts []string, sep string) string {
	if rest := len(texts) - maxShown; rest > 0 {
		return strings.Join(texts[:maxShown], sep) + fmt.Sprintf(" and %d more", rest)
	}
	return strings.Join(texts, sep)
}

// Keep writes the pairs that stand to StateFile, root's, making its directory where missing.
func Keep(m effect.Machine, stand []Pair) error {
	for _, dir := range []string{path.Dir(path.Dir(StateFile)), path.Dir(StateFile)} {
		if _, err := m.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			if err := m.Mkdir(dir, 0o755); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	text := ""
	for _, p := range stand {
		text += p.String() + "\n"
	}
	return m.WriteAtomic(StateFile, []byte(text), effect.Attrs{Mode: 0o644})
}
