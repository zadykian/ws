package notify

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

const (
	// StateFile holds the names of the verdict that the bot last heard, a line each. Its absence is
	// a verdict that passes, so a new host that passes sends nothing.
	StateFile = "/var/lib/ws/notify/verdict"
	// NoReport is the fault of a doctor's run that gave no report that parses.
	NoReport = "no report"
)

// Fault is one line of the doctor's verdict: a check that failed or timed out, by its name and its
// hint, or an error of mise's, named mise.
type Fault struct {
	Name, Hint string
}

// Verdict reads the faults of mise's doctor's JSON, sorted by name. A blocked check is left out,
// as the report lists the check that blocks it. Output that does not parse, or an exit that is not 0 with
// no fault, gives the one fault NoReport.
func Verdict(report []byte, code int) []Fault {
	var r struct {
		Errors []string `json:"errors"`
		Checks []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
			Hint   string `json:"hint"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(report, &r); err != nil || r.Checks == nil && r.Errors == nil {
		return []Fault{{Name: NoReport}}
	}
	var faults []Fault
	for _, c := range r.Checks {
		if c.Status == "fail" || c.Status == "error" {
			faults = append(faults, Fault{Name: c.Name, Hint: c.Hint})
		}
	}
	for _, e := range r.Errors {
		faults = append(faults, Fault{Name: "mise", Hint: e})
	}
	if len(faults) == 0 && code != 0 {
		return []Fault{{Name: NoReport}}
	}
	slices.SortStableFunc(faults, func(a, b Fault) int { return strings.Compare(a.Name, b.Name) })
	return faults
}

// Names returns the faults' names, each once: what a change of verdict compares, as a hint's change
// alone is none.
func Names(faults []Fault) []string {
	var names []string
	for _, f := range faults {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Message is the text that the bot sends for the verdict.
func Message(faults []Fault) string {
	if len(faults) == 0 {
		return "the doctor passes again"
	}
	lines := []string{"the doctor fails:"}
	for _, f := range faults {
		line := "- " + f.Name
		if f.Hint != "" {
			line += ": " + f.Hint
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// Changed reports whether the faults' names differ from those of StateFile.
func Changed(m effect.Machine, faults []Fault) (bool, error) {
	text, err := m.ReadFile(StateFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	var kept []string
	for line := range strings.Lines(string(text)) {
		kept = append(kept, strings.TrimSuffix(line, "\n"))
	}
	return !slices.Equal(kept, Names(faults)), nil
}

// Keep writes the faults' names to StateFile, root's, making its directory where missing.
func Keep(m effect.Machine, faults []Fault) error {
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
	for _, n := range Names(faults) {
		text += n + "\n"
	}
	return m.WriteAtomic(StateFile, []byte(text), effect.Attrs{Mode: 0o644})
}
