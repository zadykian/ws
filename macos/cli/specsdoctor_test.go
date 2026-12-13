package cli

import (
	"maps"
	"os"
	"os/exec"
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

// The check agent passes where seward's agent lists both keys of the .pub files, and fails where it
// lists one, the same one twice, or none.
func TestMacDoctorAgentCheckWantsBothKeys(t *testing.T) {
	run := macDoctorChecks(t)["agent"].Run
	auth, sign := "ssh-ed25519 AAAAauth ws-auth", "ssh-ed25519 AAAAsign ws-sign"
	for _, c := range []struct {
		name, listed string
		pass         bool
	}{
		{"both and another", "ssh-ed25519 AAAAother x\n" + sign + "\n" + auth + "\n", true},
		{"auth alone", auth + "\n", false},
		{"auth twice", auth + "\n" + auth + "\n", false},
		{"no key", "The agent has no identities.\n", false},
		{"nothing", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			home, bin := t.TempDir(), t.TempDir()
			ssh := filepath.Join(home, ".ssh")
			for path, text := range map[string]string{
				filepath.Join(ssh, "ws-auth.pub"): auth + "\n",
				filepath.Join(ssh, "ws-sign.pub"): sign + "\n",
				filepath.Join(bin, "listed"):      c.listed,
				filepath.Join(bin, "ssh-add"):     "#!/bin/sh\ncat \"" + filepath.Join(bin, "listed") + "\"\n",
			} {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o700); err != nil { //nolint:gosec // ssh-add is a stand-in that sh runs
					t.Fatal(err)
				}
			}
			cmd := exec.Command("sh", "-c", run) //nolint:gosec // the role's own check, read from the tree
			cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
			out, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil {
				t.Fatal(err)
			}
			if pass := cmd.ProcessState.ExitCode() == 0; pass != c.pass {
				t.Errorf("the check passed = %t, output %q; want %t", pass, out, c.pass)
			}
		})
	}
}
