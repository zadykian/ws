package cli

import (
	"os"
	"slices"
	"strings"
	"testing"
	"text/template"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// The swap and vm.swappiness are the kernel's, which a container shares with its host, so base's
// units that set them are tried on the fake machine alone.

const swappinessFile = "/etc/sysctl.d/99-swappiness.conf"

// baseUnits loads the specs of side for its default values on m and u, and returns their units in
// the order they run, with what they say on out.
func baseUnits(t *testing.T, side string, m *effecttest.Machine, u *effecttest.Units) ([]kind.Unit, *effecttest.Out) {
	out := &effecttest.Out{}
	return loadSpecs(t, kind.Env{M: m, U: u, Out: out, Data: sideValues(t)[side], Side: side, Self: selfPath}), out
}

func TestBaseSwapOffInAContainer(t *testing.T) {
	t.Parallel()
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv", "/run/systemd/container"} {
		m := effecttest.NewMachine()
		m.Files[mark] = nil
		units, out := baseUnits(t, "host", m, &effecttest.Units{})
		for _, name := range []string{"state/base-swap", "service/base-sysctl"} {
			if got := applyUnit(t, units, name); got != nil {
				t.Errorf("%s, %s: plan %q, want none", mark, name, got)
			}
			if !slices.Contains(out.Lines, "say: "+name+`: off on this machine, as its container is "yes"`) {
				t.Errorf("%s, %s: said %q, want the unit off", mark, name, out.Lines)
			}
		}
		if slices.ContainsFunc(m.Calls, func(c string) bool {
			return strings.Contains(c, "/proc/swaps") || strings.Contains(c, "/proc/sys/vm") || strings.HasPrefix(c, "root ")
		}) {
			t.Errorf("%s: calls %q, want no read of the swap or the kernel's settings", mark, m.Calls)
		}
	}
}

// The test reads the spec as the values fill it, and the swap's own tests show that size_mib makes
// the device's size.
func TestBaseSwapTakesTheValuesSize(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../roles/base/units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	spec := template.Must(template.New("units.toml.tmpl").Funcs(template.FuncMap{"side": func() string { return "host" }}).Parse(string(text)))
	for yml, want := range map[string]string{
		"WS_SWAP_SIZE_MIB: 64\n": "swap = { size_mib = 64, hint = ",
		"WS_SWAP_SIZE_MIB: 0\n":  "swap = { size_mib = 0, hint = ",
		"":                       "swap = { hint = ",
	} {
		v, err := values.Parse([]byte(yml))
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		if err := spec.Execute(&b, v); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "\n"+want) {
			t.Errorf("%q: the spec gives no line %q", yml, want)
		}
	}
}

func TestBaseSwappinessFileInAContainer(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/.dockerenv"] = nil
	units, _ := baseUnits(t, "guest", m, &effecttest.Units{})
	applyUnit(t, units, "file/base-swappiness")
	got := string(m.Files[swappinessFile])
	if !strings.HasPrefix(got, "# Written by github.com/zadykian/ws") || !strings.HasSuffix(got, "\nvm.swappiness = 10\n") {
		t.Errorf("the file:\n%s\nwant the header and vm.swappiness = 10", got)
	}
}
