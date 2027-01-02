package otelcol_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	dockerSocket  = "/etc/systemd/system/otelcol-docker.socket"
	dockerService = "/etc/systemd/system/otelcol-docker.service"
)

// guestUnits loads the role's units on m and u, a guest whose own values are in yml.
func guestUnits(t *testing.T, m *effecttest.Machine, u *effecttest.Units, yml string) []kind.Unit {
	v, err := values.Parse([]byte(yml))
	if err != nil {
		t.Fatal(err)
	}
	return loaded(t, m, kind.Env{U: u, Data: v, Side: "guest"})
}

// In a guest the service leads to the port of the guest's device, which is the collector's own port on
// the host. The guest holds none of the collector's units.
func TestDockerSocketProxiesTheBridgeToTheReceiver(t *testing.T) {
	t.Parallel()
	m, u := machine(), &effecttest.Units{}
	units := guestUnits(t, m, u, "WS_DOCKER_BRIDGE_IP: 172.18.0.1\n")
	if got, want := kind.Names(units), []string{"service/otelcol-docker", "state/signoz-sync"}; !slices.Equal(got, want) {
		t.Errorf("a guest loads %q, want %q", got, want)
	}
	if _, err := step.Run(t.Context(), kind.Steps(only(units, "service/otelcol-docker")), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	for path, wants := range map[string][]string{
		dockerSocket:  {"ListenStream=172.18.0.1:4317\n", "FreeBind=yes\n", "WantedBy=sockets.target\n"},
		dockerService: {"ExecStart=/usr/lib/systemd/systemd-socket-proxyd " + handles.OTLP.Port + "\n", "Requires=otelcol-docker.socket\n"},
	} {
		for _, want := range wants {
			if !strings.Contains(string(m.Files[path]), want) {
				t.Errorf("%s lacks %q:\n%s", path, want, m.Files[path])
			}
		}
	}
	for _, want := range []string{"enable otelcol-docker.socket", "start otelcol-docker.socket"} {
		if !strings.Contains(strings.Join(u.Calls, "\n"), want) {
			t.Errorf("calls %q lack %q", u.Calls, want)
		}
	}
}

// A second run changes nothing, and a moved bridge address restarts the socket.
func TestDockerSocketFollowsTheBridgeAddress(t *testing.T) {
	t.Parallel()
	m, u := machine(), &effecttest.Units{}
	units := func(yml string) []kind.Unit { return only(guestUnits(t, m, u, yml), "service/otelcol-docker") }
	if _, err := step.Run(t.Context(), kind.Steps(units("")), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if got := rolestest.Changes(t, units("")[0]); len(got) != 0 {
		t.Fatalf("a second plan has %q, want none", got)
	}
	u.Calls = nil
	if _, err := step.Run(t.Context(), kind.Steps(units("WS_DOCKER_BRIDGE_IP: 172.19.0.1\n")), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(m.Files[dockerSocket]), "ListenStream=172.19.0.1:4317\n") {
		t.Errorf("%s =\n%s\nwant the new address", dockerSocket, m.Files[dockerSocket])
	}
	if !slices.Contains(u.Calls, "restart otelcol-docker.socket") {
		t.Errorf("calls %q lack the socket's restart", u.Calls)
	}
}
