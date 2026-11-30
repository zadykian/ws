package ikeward_test

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// withTools puts ikeward's binary and strongSwan's swanctl on m, as setup does.
func withTools(m *effecttest.Machine) *effecttest.Machine {
	for _, tool := range []string{ikewardinstall.Binary, ikeward.Swanctl} {
		m.Files[tool] = []byte("tool")
	}
	return m
}

// readyOf runs Ready for lab's install on m, with setup's tools and dryRun, and returns its error
// and its output.
func readyOf(m *effecttest.Machine, dryRun bool) (string, error) {
	withTools(m)
	var out bytes.Buffer
	i := installer(m, &out)
	i.DryRun = dryRun
	err := i.Ready(context.Background())
	return out.String(), err
}

func TestReadyAsksNoStatusWithNoProfile(t *testing.T) {
	m := switchMachine("none")
	if _, err := readyOf(m, false); err != nil {
		t.Fatal(err)
	}
	taken(t, m.Calls, statusLine)
}

func TestReadyGoesOnWhereTheVPNIsOff(t *testing.T) {
	m := installed()
	if _, err := readyOf(m, false); err != nil {
		t.Fatal(err)
	}
	inOrder(t, m.Calls, "stat "+ikeward.ConfDir, "root "+statusLine)
}

// While the VPN is on, ikeward's install starts charon again, which drops a floor the new settings
// lack: one that a daemon's reject holds.
func TestReadyRefusesWhileTheVPNIsOnAndNamesTheOrder(t *testing.T) {
	m := installed()
	m.Results[statusLine] = effecttest.Result{Out: []byte("ok\n")}
	_, err := readyOf(m, false)
	if err == nil || !strings.Contains(err.Error(), "run ws macos ikeward off, then install, then on") {
		t.Errorf("err = %v, want one that names off, install and on", err)
	}
}

func TestReadyRefusesAFailingVPNWithIkewardsOutput(t *testing.T) {
	for _, code := range []int{1, 2, 3} {
		m := installed()
		m.Results[statusLine] = effecttest.Result{Out: []byte("charon: dead\n"), Err: exit(code)}
		out, err := readyOf(m, false)
		if err == nil || !strings.Contains(err.Error(), "ws macos ikeward off") || out != "charon: dead\n" {
			t.Errorf("status %d: err = %v, out = %q, want ikeward's output and off named", code, err, out)
		}
	}
}

func TestReadyRefusesWhileADaemonYields(t *testing.T) {
	m := installed()
	m.Files[tunnel.For("lab").State] = []byte(stateAt("none", floorsText))
	_, err := readyOf(m, false)
	if err == nil || !strings.Contains(err.Error(), "lab yields "+floorsText) ||
		!strings.Contains(err.Error(), "ws macos ikeward off") {
		t.Errorf("err = %v, want the daemon's yield and off named", err)
	}
}

// Without setup's tools, ikeward's install fails after the secrets' touches, a dry run's too.
func TestReadyRefusesWhereSetupLeftOutATool(t *testing.T) {
	for _, tool := range []string{ikewardinstall.Binary, ikeward.Swanctl} {
		for _, dryRun := range []bool{false, true} {
			m := installed()
			i := installer(withTools(m), &bytes.Buffer{})
			delete(m.Files, tool)
			i.DryRun = dryRun
			err := i.Ready(context.Background())
			if err == nil || !strings.Contains(err.Error(), tool+" is missing") ||
				!strings.Contains(err.Error(), "run ws macos setup") {
				t.Errorf("%s, dry run %t: err = %v, want the tool and setup named", tool, dryRun, err)
			}
			taken(t, m.Calls, "root ")
		}
	}
}

// ikeward's dry run changes nothing, so it passes whatever the VPN does.
func TestReadyPassesADryRun(t *testing.T) {
	for name, set := range map[string]func(*effecttest.Machine){
		"on":      func(m *effecttest.Machine) { m.Results[statusLine] = effecttest.Result{} },
		"failing": func(m *effecttest.Machine) { m.Results[statusLine] = effecttest.Result{Err: exit(1)} },
		"a yield": func(m *effecttest.Machine) {
			m.Files[tunnel.For("lab").State] = []byte(stateAt("none", floorsText))
		},
	} {
		m := installed()
		set(m)
		if _, err := readyOf(m, true); err != nil || slices.Contains(m.Calls, "root "+statusLine) {
			t.Errorf("%s: err = %v, calls = %q, want a pass with no status", name, err, m.Calls)
		}
	}
}
