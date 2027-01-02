package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

const (
	hostsFile      = "/etc/hosts"
	cloudHostsFile = "/etc/cloud/templates/hosts.debian.tmpl"
)

func TestHostsFileNamesEachGuestAtItsAddressInTheHostsSlot(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte("box\n")
	m.Dirs["/etc"] = 0o755
	units := loadHost(t, kind.Env{M: m}, slotHost(t, m))
	if got := applyUnit(t, units, "file/incus-hosts"); len(got) != 1 {
		t.Fatalf("first plan %q, want the one write", got)
	}
	text := string(m.Files[hostsFile])
	want := "127.0.0.1 localhost\n127.0.1.1 box\n10.99.72.10 lab.box\n10.99.72.11 build.box\n\n# The following lines"
	if !strings.HasPrefix(text, "# Written by github.com/zadykian/ws") || !strings.Contains(text, want) ||
		!strings.Contains(text, "\nff02::3 ip6-allhosts\n") ||
		!strings.Contains(text, "\n::1 localhost ip6-localhost ip6-loopback\n") {
		t.Errorf("/etc/hosts:\n%s", text)
	}
	if got := applyUnit(t, units, "file/incus-hosts"); got != nil {
		t.Errorf("second plan %q, want none: the bytes are the same", got)
	}
}

func TestHostsFileFailsWhereTheHostsNameIsEmpty(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	units := loadHost(t, kind.Env{M: m}, slotHost(t, m))
	if _, err := planned(t, units, "file/incus-hosts"); err == nil || !strings.Contains(err.Error(), "/etc/hostname is empty") {
		t.Errorf("plan = %v, want the empty hostname refused", err)
	}
	if _, ok := m.Files[hostsFile]; ok {
		t.Error("an empty hostname wrote /etc/hosts")
	}
}

// A host with no WS_SLOT is in slot 0, so its hosts file is written as any other's.
func TestHostsFileIsWrittenWhereNoSlotIsSet(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte("box\n")
	m.Dirs["/etc"] = 0o755
	if got := applyUnit(t, loadHost(t, kind.Env{M: m}, hostPlaced(t, "")), "file/incus-hosts"); len(got) != 1 || !strings.Contains(string(m.Files[hostsFile]), "127.0.1.1 box\n") {
		t.Errorf("with no slot: plan %q, file %q, want the host's names written", got, m.Files[hostsFile])
	}
}

// cloud-init writes /etc/hosts at each boot from its template, where user data or vendor data
// asks for it. No setting of the machine's own wins over them. So the template holds the guests'
// names too, where the machine has cloud-init's directory of templates.
func TestCloudInitsTemplateHoldsTheGuestsNamesWhereItsDirectoryIsThere(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte("box\n")
	units := loadHost(t, kind.Env{M: m}, slotHost(t, m))
	if got := applyUnit(t, units, "file/incus-cloud-hosts"); got != nil || len(m.Files[cloudHostsFile]) != 0 {
		t.Errorf("without the directory: plan %q, file %q, want none", got, m.Files[cloudHostsFile])
	}
	for _, dir := range []string{"/etc", "/etc/cloud", "/etc/cloud/templates"} {
		m.Dirs[dir] = 0o755
	}
	if got := applyUnit(t, units, "file/incus-cloud-hosts"); len(got) != 1 || !strings.Contains(string(m.Files[cloudHostsFile]), "10.99.72.10 lab.box\n") {
		t.Errorf("with the directory: plan %q, file %q, want the guests' names", got, m.Files[cloudHostsFile])
	}
	if strings.Contains(string(m.Files[cloudHostsFile]), "$") || strings.Contains(string(m.Files[cloudHostsFile]), "{{") {
		t.Errorf("the template holds a mark that cloud-init would render:\n%s", m.Files[cloudHostsFile])
	}
}
