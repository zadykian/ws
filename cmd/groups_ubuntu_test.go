//go:build linux

package cmd

import (
	"os"
	"slices"
	"strings"
	"testing"

	ubuntucli "github.com/zadykian/ws/ubuntu/cli"
)

func TestUbuntuGroupOnLinux(t *testing.T) {
	t.Parallel()
	p := fakeProcess()
	if status, stdout, _ := runGroups(p, "ubuntu", "guest"); status != 0 || !strings.Contains(stdout, "Available Commands:") || !strings.Contains(stdout, "\n  setup ") {
		t.Errorf("status = %d, stdout = %q, want the commands of ubuntu guest", status, stdout)
	}
	if status, stdout, _ := runGroups(p, "ubuntu", "host"); status != 0 || !strings.Contains(stdout, "\n  setup ") || !strings.Contains(stdout, "\n  fans ") || strings.Contains(stdout, "\n  cable ") {
		t.Errorf("status = %d, stdout = %q, want the commands of ubuntu host, and no cable", status, stdout)
	}
	if status, stdout, _ := runGroups(p, "unit"); status != 0 || !strings.Contains(stdout, "\n  list ") {
		t.Errorf("status = %d, stdout = %q, want the commands of unit", status, stdout)
	}
	if _, stdout, _ := runGroups(p); !strings.Contains(stdout, "\n  ubuntu ") || !strings.Contains(stdout, "\n  unit ") {
		t.Errorf("help = %q, want a line for ubuntu and for unit", stdout)
	}
}

func TestUpdateEndsInASidesSetupOnLinux(t *testing.T) {
	t.Parallel()
	if status, stdout, _ := runGroups(fakeProcess(), "update", "--help"); status != 0 || !strings.Contains(stdout, "ws ubuntu guest setup or ws ubuntu host setup, and none where it has no side yet") {
		t.Errorf("status = %d, stdout = %q, want an update that ends in ws ubuntu guest or host setup", status, stdout)
	}
}

func TestTheServersMachineHidesTheSecretInputs(t *testing.T) {
	t.Parallel()
	m := serverMachine()
	if want := ubuntucli.SecretInputs(); len(want) == 0 || !slices.Equal(m.Hidden, want) || m.Sudo == nil || len(m.Sudo) != 0 {
		t.Errorf("the machine hides %q with sudo %q; want %q, with root's commands bare", m.Hidden, m.Sudo, want)
	}
}

func TestTheServersMachineReadsInProcessAsRootAlone(t *testing.T) {
	t.Parallel()
	if got, want := serverMachine().UserReads, os.Geteuid() == 0; got != want {
		t.Errorf("UserReads = %v at euid %d, want %v", got, os.Geteuid(), want)
	}
}
