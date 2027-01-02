package wifi_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// fakeIw stands in for iw, as no test machine has a wireless link. It keeps a link's power save in
// the file save beside wireless. A link with no such file has no switch, and fails as iw does.
const fakeIw = `#!/bin/sh
save="NET/$2/save"
[ -e "$save" ] || { echo "command failed: Operation not supported (-95)" >&2; exit 161; }
case "$3 $4" in
"get power_save") echo "Power save: $(cat "$save")" ;;
"set power_save") echo "$5" >"$save" ;;
*) exit 2 ;;
esac
`

func TestPowerSaveGoesOffOnEachWirelessLink(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		// first and last are the links' power save, in the order of the loop, and "" for none.
		first, last string
		due         bool
		// refused is the link that fails the run, or "".
		refused string
	}{
		"off on both":              {"off", "off", false, ""},
		"on for the first alone":   {"on", "off", true, ""},
		"on for the last alone":    {"off", "on", true, ""},
		"no switch on the first":   {"", "off", true, "wlp4s0"},
		"no switch on the last":    {"on", "", true, "wlx0a"},
		"an answer that is no off": {"offline", "off", true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newPowerSave(t, map[string]string{"wlp4s0": c.first, "wlx0a": c.last})
			if out, ok := s.shell(t, s.Check); ok == c.due {
				t.Errorf("due = %t at first, want %t; the check prints %q", !ok, c.due, out)
			}
			out, ok := s.shell(t, s.Command)
			if c.refused != "" {
				if want := "iw sets no power save on " + c.refused + "\n"; ok || !strings.HasSuffix(out, want) {
					t.Errorf("the run passes: %t, and prints %q; want a failure that ends with %q", ok, out, want)
				}
				return
			}
			if !ok {
				t.Fatalf("the run fails: %q", out)
			}
			if out, ok := s.shell(t, s.Check); !ok {
				t.Errorf("still due after its run: %q", out)
			}
		})
	}
}

// powerSave is the unit's run on a /sys/class/net of the test's, net, with the fake iw in bins.
type powerSave struct {
	Command   []string `toml:"command"`
	Check     []string `toml:"check"`
	net, bins string
}

// newPowerSave makes the links of saves, and a wired one, which has no switch.
func newPowerSave(t *testing.T, saves map[string]string) powerSave {
	t.Helper()
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		State map[string]struct {
			Run powerSave `toml:"run"`
		} `toml:"state"`
	}
	if err := toml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	s := spec.State["wifi-power-save"].Run
	s.net, s.bins = t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(s.net, "enp5s0"), 0o700); err != nil {
		t.Fatal(err)
	}
	for link, save := range saves {
		if err := os.MkdirAll(filepath.Join(s.net, link, "wireless"), 0o700); err != nil {
			t.Fatal(err)
		}
		if save == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(s.net, link, "save"), []byte(save+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	effecttest.WriteProgram(t, filepath.Join(s.bins, "iw"), strings.ReplaceAll(fakeIw, "NET", s.net))
	return s
}

// shell runs a command line of the unit, and returns its output and whether it exited 0.
func (s powerSave) shell(t *testing.T, line []string) (string, bool) {
	t.Helper()
	if len(line) != 3 || !strings.Contains(line[2], net+"/") {
		t.Fatalf("%q is no shell line that reads %s", line, net)
	}
	cmd := exec.CommandContext(t.Context(), line[0], line[1], strings.ReplaceAll(line[2], net, s.net)) //nolint:gosec // G204: the role's own line
	cmd.Env = []string{"PATH=" + s.bins + ":/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}
