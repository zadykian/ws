package incus

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// keysPush is lab's values with the VPN's keys after them, on a machine where lab runs and its copy
// sums to sum.
func keysPush(sum string) (Pushed, *effecttest.Machine) {
	m := effecttest.NewMachine()
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_PRIVATE_NETWORK: true")
	m.Results[guestList] = effecttest.Result{Out: []byte(runningLab)}
	m.Results[key(inGuest("lab", sumScript, "/etc/ws/values.yml"))] = effecttest.Result{Out: []byte(sum + "  /etc/ws/values.yml\n")}
	return Pushed{M: m, Guest: "lab", From: "/etc/ws/guests/lab/values.yml", To: "/etc/ws/values.yml", Mode: "0600",
		Optional: true, After: "WS_PRIVATE_DNS: 10.20.0.53\n"}, m
}

const withKeys = "WS_PRIVATE_NETWORK: true\nWS_PRIVATE_DNS: 10.20.0.53\n"

// The guest's copy is the file with the keys after it, which the guest compares and the push
// writes whole through incus exec.
func TestTheKeysAfterAFileGoInTheGuestsCopy(t *testing.T) {
	p, _ := keysPush(fmt.Sprintf("%x", sha256.Sum256([]byte(withKeys))))
	if changes, err := p.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("a copy that holds the keys: changes = %v, err = %v, want none", changes, err)
	}
	p, m := keysPush(fmt.Sprintf("%x", sha256.Sum256([]byte("WS_PRIVATE_NETWORK: true"))))
	m.Results[key(inGuest("lab", writeScript, "/etc/ws/values.yml", "0600"))] = effecttest.Result{}
	changes, err := p.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("a copy that lacks the keys: changes = %v, err = %v, want the push", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) != 1 || m.Inputs[0] != withKeys {
		t.Errorf("the guest's copy = %q, want %q", m.Inputs, withKeys)
	}
}

// The setup of the guest of WS_PRIVATE_NETWORK pushes its values with the host's resolver after
// them, and another guest's as they are.
func TestTheVPNsGuestsSetupPushesTheResolver(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte(sourcesGuests + "WS_IKEWARD_PROFILE: /root/vpn/c\nWS_IKEWARD_DNS: 10.20.0.53\n" +
		"WS_IKEWARD_DOMAINS: [example.internal]\nWS_IKEWARD_FLOORS: [10.20.0.0/16]\n")
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_TUNNEL_ADDRESS: 10.99.1.1/24\nWS_PRIVATE_NETWORK: true\n")
	h, err := values.LoadHost(m, "/etc/ws/values.yml")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"lab": "WS_PRIVATE_DNS: 10.20.0.53\nWS_PRIVATE_DOMAINS: [example.internal]\n", "build": ""}
	for _, g := range h.Incus.Guests {
		for _, s := range SetUp(m, g, release, false, false, &effecttest.Out{}) {
			if p, ok := s.(Pushed); ok && p.To == guestValuesPath && p.After != want[g.Name] {
				t.Errorf("%s's values push %q after the file, want %q", g.Name, p.After, want[g.Name])
			}
		}
	}
}
