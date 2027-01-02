package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

const containerdDropIn = "/etc/systemd/system/containerd.service.d/ws.conf"

// A guest's containerd keeps its root on the volume of Docker's data, and runs before Docker.
func TestGuestsContainerdKeepsItsRootOnDockersVolume(t *testing.T) {
	t.Parallel()
	m := dockerMachine()
	units := loadSpecs(t, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: values.Default(), Side: "guest", Self: selfPath})
	applyUnit(t, units, "service/containerd")
	got := string(m.Files[containerdDropIn])
	if !strings.Contains(got, "\nExecStart=\nExecStart=/usr/bin/containerd --root /var/lib/docker/containerd\n") {
		t.Errorf("%s =\n%s\nwant ExecStart cleared, then containerd with its root on Docker's volume", containerdDropIn, got)
	}
	names := kind.Names(units)
	if c, d := slices.Index(names, "service/containerd"), slices.Index(names, "service/docker"); c < 0 || d < c {
		t.Errorf("containerd runs at %d and docker at %d, want containerd first", c, d)
	}
}

// A host's containerd keeps its default root: its Docker data is no volume's.
func TestHostsContainerdKeepsItsRoot(t *testing.T) {
	t.Parallel()
	if slices.Contains(specLines(t, "host", values.DefaultHost()), "service/containerd") {
		t.Error("the host's units hold service/containerd, want none")
	}
}
