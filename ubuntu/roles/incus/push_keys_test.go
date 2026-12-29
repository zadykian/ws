package incus

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// keysPush is lab's values with the VPN's keys after them, on a machine where lab runs and its copy
// sums to sum.
func keysPush(sum string) (Pushed, *effecttest.Machine) {
	m := effecttest.NewMachine()
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_NVIDIA_GPU_ENABLED: true")
	m.Results[guestList] = effecttest.Result{Out: []byte(runningLab)}
	m.Results[key(inLab(sumScript, "/etc/ws/values.yml"))] = effecttest.Result{Out: []byte(sum + "  /etc/ws/values.yml\n")}
	return Pushed{M: m, Guest: "lab", From: "/etc/ws/guests/lab/values.yml", To: "/etc/ws/values.yml", Mode: "0600",
		Empty: true, After: "WS_VPN_DNS: 10.20.0.53\n"}, m
}

// pushedTo lets the guest take what the command with args reads, and returns each input.
func pushedTo(m *effecttest.Machine, args []string) *[]string {
	var inputs []string
	m.Streamers = map[string]effecttest.Streamer{key(args): func(_ context.Context, spec effect.StreamSpec) (int, error) {
		if spec.Stdin == nil {
			inputs = append(inputs, "")
			return 0, nil
		}
		data, err := io.ReadAll(spec.Stdin)
		inputs = append(inputs, string(data))
		return 0, err
	}}
	return &inputs
}

const withKeys = "WS_NVIDIA_GPU_ENABLED: true\nWS_VPN_DNS: 10.20.0.53\n"

// The guest's copy is the file with the keys after it, which the guest compares and the push
// writes whole through incus exec.
func TestTheKeysAfterAFileGoInTheGuestsCopy(t *testing.T) {
	t.Parallel()
	p, _ := keysPush(fmt.Sprintf("%x", sha256.Sum256([]byte(withKeys))))
	if changes, err := p.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("a copy that holds the keys: changes = %v, err = %v, want none", changes, err)
	}
	p, m := keysPush(fmt.Sprintf("%x", sha256.Sum256([]byte("WS_NVIDIA_GPU_ENABLED: true"))))
	got := pushedTo(m, inLab(writeScript, "/etc/ws/values.yml", "0600"))
	changes, err := p.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("a copy that lacks the keys: changes = %v, err = %v, want the push", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*got, []string{withKeys}) {
		t.Errorf("the guest's copy = %q, want %q", *got, withKeys)
	}
}

// hostKeys is a host's WS_KEYS, and pushedKeys as each guest's copy takes it, with the host's switch
// of the night's upgrades.
const (
	hostKeys   = "WS_KEYS: [{name: spare, key: " + spareLine + "}]\n"
	pushedKeys = "WS_KEYS:\n    - name: spare\n      key: " + spareLine + "\nWS_NIGHTLY_UPGRADES_ENABLED: true\n"
	spareLine  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAABAgMEBQYHCAkKCwwNDg8QERITFBUWFxgZGhscHR4f spare"
)

// Each guest's setup pushes its values with the host's keys after them, a guest with no file of
// its own too. On a host whose VPN is on, the host's resolver comes before.
func TestEachGuestsSetupPushesTheResolver(t *testing.T) {
	t.Parallel()
	vpn := "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\nWS_VPN_FLOORS: [10.20.0.0/16]\n"
	for host, want := range map[string]string{
		slotGuests + "WS_VPN_ENABLED: true\n" + vpn: "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\n" + pushedKeys,
		slotGuests + "WS_VPN_ENABLED: true\n":       pushedKeys,
		slotGuests + vpn:                            pushedKeys,
	} {
		m := effecttest.NewMachine()
		vpnHostFiles(m, host+hostKeys)
		m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_NVIDIA_GPU_ENABLED: true\n")
		h, err := values.LoadHost(m, "/etc/ws/values.yml")
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range h.Incus.Guests {
			for _, s := range SetUp(m, g, release, false, &effecttest.Out{}) {
				if p, ok := s.(Pushed); ok && p.To == guestValuesPath && p.After != want {
					t.Errorf("%s's values push %q after the file, want %q", g.Name, p.After, want)
				}
			}
		}
	}
}

// A guest with no file of its own, whose copy took the VPN's resolver, loses it once the VPN
// is off. Its copy then holds the host's keys alone.
func TestAGuestWithNoFileLosesTheResolverWithTheVPN(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte(slotGuests + hostKeys)
	m.Results[guestList] = effecttest.Result{Out: []byte(runningLab)}
	was := "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\n" + pushedKeys
	m.Results[key(inLab(sumScript, guestValuesPath))] = effecttest.Result{
		Out: fmt.Appendf(nil, "%x  %s\n", sha256.Sum256([]byte(was)), guestValuesPath)}
	got := pushedTo(m, inLab(writeScript, guestValuesPath, "0600"))
	h, err := values.LoadHost(m, "/etc/ws/values.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range SetUp(m, h.Incus.Guests[0], release, false, &effecttest.Out{}) {
		p, ok := s.(Pushed)
		if !ok || p.To != guestValuesPath {
			continue
		}
		changes, err := p.Plan(t.Context())
		if err != nil || len(changes) != 1 {
			t.Fatalf("changes = %v, err = %v, want the push", changes, err)
		}
		if err := changes[0].Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(*got, []string{pushedKeys}) {
			t.Errorf("the guest's copy = %q, want %q", *got, pushedKeys)
		}
		return
	}
	t.Fatal("lab's setup pushes no values")
}

// Where the host holds no file, a push that takes keys writes them alone as the guest's copy, as
// review's WS_REVIEW does. One with no keys empties the copy.
func TestPushedWritesTheKeysWhereTheHostHoldsNoFile(t *testing.T) {
	t.Parallel()
	p, m := keysPush(fmt.Sprintf("%x", sha256.Sum256([]byte("WS_NVIDIA_GPU_ENABLED: true"))))
	delete(m.Files, p.From)
	p.After = "WS_REVIEW: {}\n"
	got := pushedTo(m, inLab(writeScript, "/etc/ws/values.yml", "0600"))
	changes, err := p.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v, want the push", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*got, []string{p.After}) {
		t.Errorf("the guest's copy = %q, want %q", *got, p.After)
	}
	p, _ = keysPush(fmt.Sprintf("%x", sha256.Sum256([]byte(p.After))))
	delete(p.M.(*effecttest.Machine).Files, p.From)
	p.After = "WS_REVIEW: {}\n"
	if changes, err := p.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("a copy that holds the keys alone: changes = %v, err = %v, want none", changes, err)
	}
	p.After = ""
	if changes, err := p.Plan(t.Context()); err != nil || len(changes) != 1 {
		t.Errorf("no file and no keys: changes = %v, err = %v, want the copy emptied", changes, err)
	}
}
