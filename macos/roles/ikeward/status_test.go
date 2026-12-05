package ikeward_test

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/ikeward"
)

// statusMachine has ikeward's status ending in vpn: nil is on, and an exit is that status.
func statusMachine(vpn error) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[statusLine] = effecttest.Result{Out: []byte("ikeward says\n"), Err: vpn}
	return m
}

// statusOf runs the status, and returns its exit status and its text.
func statusOf(t *testing.T, m *effecttest.Machine) (int, string) {
	var out bytes.Buffer
	code, err := ikeward.Switch{M: m, Out: &out}.Show(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return code, out.String()
}

func TestStatusPrintsIkewardWhereOn(t *testing.T) {
	code, out := statusOf(t, statusMachine(nil))
	if code != 0 || out != "ikeward: on\nikeward says\n" {
		t.Errorf("status = %d, out = %q, want 0 and ikeward's text alone", code, out)
	}
}

func TestStatusExitsWithIkewardsStatusWhereOff(t *testing.T) {
	code, out := statusOf(t, statusMachine(exit(5)))
	if code != 5 || out != "ikeward: off\nikeward says\n" {
		t.Errorf("status = %d, out = %q, want 5 and ikeward's text alone", code, out)
	}
}

// Any status but 0 and 5 reads as failing, with its status, and names off, or install where
// ikeward holds no profile.
func TestStatusReadsAnyOtherAsFailing(t *testing.T) {
	for _, code := range []int{1, 2, 3} {
		for profile, want := range map[bool]string{true: "run ws macos ikeward off, then on",
			false: "ikeward holds no profile, as /etc/ikeward is missing: run ws macos ikeward install"} {
			m := statusMachine(exit(code))
			if profile {
				m.Dirs[ikeward.ConfDir] = 0o755
			}
			got, out := statusOf(t, m)
			if got != 1 || !strings.Contains(out, fmt.Sprintf("ikeward: failing, as its status exits %d\n", code)) ||
				!strings.Contains(out, "ikeward says") || !strings.Contains(out, want) || strings.Contains(out, "neither") {
				t.Errorf("status %d, profile %t: exit %d, out = %q, want 1, the status and %q", code, profile, got, out, want)
			}
		}
	}
}

// Status reads nothing but ikeward's own: no daemon's state, no values.
func TestStatusReadsNoDaemonAndNoValues(t *testing.T) {
	for name, vpn := range map[string]error{"on": nil, "off": exit(5)} {
		m := statusMachine(vpn)
		statusOf(t, m)
		if want := []string{"root " + statusLine}; !slices.Equal(m.Calls, want) {
			t.Errorf("%s: calls = %q, want %q alone", name, m.Calls, want)
		}
	}
}
