package cli

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// doctorCheck is an entry of mise's [doctor.checks].
type doctorCheck struct {
	Description string `toml:"description"`
	Run         string `toml:"run"`
	Hint        string `toml:"hint"`
	Timeout     string `toml:"timeout"`
}

// macDoctorChecks returns the checks of the root's mise file and the roles', by name.
func macDoctorChecks(t *testing.T) map[string]doctorCheck {
	t.Helper()
	checks := map[string]doctorCheck{}
	for _, f := range append(macMiseFiles(t), filepath.Join(macTreeRoot, macRoleFile)) {
		text, err := os.ReadFile(f) //nolint:gosec // a file of the tree, found by the test
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			Doctor struct {
				Checks map[string]doctorCheck `toml:"checks"`
			} `toml:"doctor"`
		}
		if err := toml.Unmarshal(text, &c); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for name, check := range c.Doctor.Checks {
			if _, twice := checks[name]; twice {
				t.Errorf("the check %s is in two files, %s the second, and the later replaces the other", name, f)
			}
			checks[name] = check
		}
	}
	return checks
}

// Each check sets its keys, as mise prints the hint alone of a fail, and ends a check at 10 s where
// it sets none. run, description and hint are templates of mise's, so none holds a tag.
func TestMacDoctorChecksHoldTheirKeys(t *testing.T) {
	t.Parallel()
	checks := macDoctorChecks(t)
	if got, want := slices.Sorted(maps.Keys(checks)), []string{"agent", "servers", "tailnet", "values"}; !slices.Equal(got, want) {
		t.Errorf("the Mac's checks are %q, want %q", got, want)
	}
	for name, c := range checks {
		if c.Description == "" || c.Run == "" || c.Hint == "" || c.Timeout == "" {
			t.Errorf("the check %s = %+v, want a description, a run, a hint and a timeout", name, c)
		}
		for _, text := range []string{c.Description, c.Run, c.Hint} {
			if strings.Contains(text, "{{") || strings.Contains(text, "{%") {
				t.Errorf("the check %s holds a template's tag: %q", name, text)
			}
		}
	}
}
