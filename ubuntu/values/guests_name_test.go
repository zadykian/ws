package values

import (
	"strings"
	"testing"
)

// The Mac reaches the host as host.NAME, which a guest named host would take as GUEST.NAME.
func TestGuestsRefuseTheNameHost(t *testing.T) {
	t.Parallel()
	for name, refused := range map[string]bool{"host": true, "hosts": false, "host-a": false, "main": false} {
		data := "WS_INCUS_GUESTS:\n  - {name: " + name + ", address: 10.99.0.10, cpu: 1, memory: 1GiB, disk: 1GiB, docker: 1GiB}\n"
		_, err := ParseHost([]byte(data))
		if got := err != nil && strings.Contains(err.Error(), "the Mac's name for the host itself"); got != refused {
			t.Errorf("the guest %s: ParseHost = %v, want refused %v", name, err, refused)
		}
	}
}

// SigNoz's route takes its name at every port, so a guest of that name would have no port open.
func TestGuestsRefuseTheNameSignoz(t *testing.T) {
	t.Parallel()
	for name, refused := range map[string]bool{"signoz": true, "signoz-a": false} {
		_, err := ParseHost([]byte("WS_INCUS_GUESTS:\n  - {name: " + name + "}\n"))
		if got := err != nil && strings.Contains(err.Error(), "SigNoz's own in the host's zone"); got != refused {
			t.Errorf("the guest %s: ParseHost = %v, want refused %v", name, err, refused)
		}
	}
}
