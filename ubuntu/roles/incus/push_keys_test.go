package incus

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// keysPush is lab's values with the VPN's keys after them, on a machine where lab runs and its copy
// sums to sum.
func keysPush(sum string) (Pushed, *effecttest.Machine) {
	m := effecttest.NewMachine()
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_NVIDIA_GPU: true")
	m.Results[guestList] = effecttest.Result{Out: []byte(runningLab)}
	m.Results[key(inGuest("lab", SumScript, "/etc/ws/values.yml"))] = effecttest.Result{Out: []byte(sum + "  /etc/ws/values.yml\n")}
	return Pushed{M: m, Guest: "lab", From: "/etc/ws/guests/lab/values.yml", To: "/etc/ws/values.yml", Mode: "0600",
		Empty: true, After: "WS_VPN_DNS: 10.20.0.53\n"}, m
}

const withKeys = "WS_NVIDIA_GPU: true\nWS_VPN_DNS: 10.20.0.53\n"

// The guest's copy is the file with the keys after it, which the guest compares and the push
// writes whole through incus exec.
func TestTheKeysAfterAFileGoInTheGuestsCopy(t *testing.T) {
	t.Parallel()
	p, _ := keysPush(fmt.Sprintf("%x", sha256.Sum256([]byte(withKeys))))
	if changes, err := p.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("a copy that holds the keys: changes = %v, err = %v, want none", changes, err)
	}
	p, m := keysPush(fmt.Sprintf("%x", sha256.Sum256([]byte("WS_NVIDIA_GPU: true"))))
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

// On a host whose VPN is on, each guest's setup pushes its values with the host's resolver after
// them, a guest with no file of its own too. On a host whose VPN is off, each pushes them as they
// are.
func TestEachGuestsSetupPushesTheResolver(t *testing.T) {
	t.Parallel()
	vpn := "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\nWS_VPN_FLOORS: [10.20.0.0/16]\n"
	for host, want := range map[string]string{
		sourcesGuests + vpn:                     "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\n",
		sourcesGuests:                           "",
		sourcesGuests + "WS_VPN: false\n" + vpn: "",
	} {
		m := effecttest.NewMachine()
		vpnHostFiles(m, host)
		m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_NVIDIA_GPU: true\n")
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

// A guest with no file of its own, whose copy took the VPN's resolver, loses it once the host's VPN
// is off: the copy is then empty.
func TestAGuestWithNoFileLosesTheResolverWithTheVPN(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte(sourcesGuests)
	m.Results[guestList] = effecttest.Result{Out: []byte(runningLab)}
	was := "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\n"
	m.Results[key(inGuest("lab", SumScript, guestValuesPath))] = effecttest.Result{
		Out: fmt.Appendf(nil, "%x  %s\n", sha256.Sum256([]byte(was)), guestValuesPath)}
	m.Results[key(inGuest("lab", writeScript, guestValuesPath, "0600"))] = effecttest.Result{}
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
		if len(m.Inputs) != 1 || m.Inputs[0] != "" {
			t.Errorf("the guest's copy = %q, want it empty", m.Inputs)
		}
		return
	}
	t.Fatal("lab's setup pushes no values")
}

// limited records how long the context of a push through incus exec had left.
type limited struct {
	*effecttest.Machine
	left time.Duration
}

func (l *limited) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if deadline, ok := ctx.Deadline(); ok {
		l.left = time.Until(deadline)
	}
	return l.Machine.RunInput(ctx, stdin, name, args...)
}

// A push with lines after the file is a file's push, so it takes a file's push's limit.
func TestAPushWithLinesAfterTakesAFilesLimit(t *testing.T) {
	t.Parallel()
	p, m := keysPush("")
	m.Results[key(inGuest("lab", writeScript, "/etc/ws/values.yml", "0600"))] = effecttest.Result{}
	l := &limited{Machine: m}
	p.M = l
	if err := (push{p}).Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if l.left < pushTimeout-time.Second || l.left > pushTimeout {
		t.Errorf("the push had %s left, want %s", l.left, pushTimeout)
	}
}

// Where the host holds no file, a push that takes keys writes them alone as the guest's copy, as
// review's WS_REVIEW does. One with no keys empties the copy.
func TestPushedWritesTheKeysWhereTheHostHoldsNoFile(t *testing.T) {
	t.Parallel()
	p, m := keysPush(fmt.Sprintf("%x", sha256.Sum256([]byte("WS_NVIDIA_GPU: true"))))
	delete(m.Files, p.From)
	p.After = "WS_REVIEW: {}\n"
	m.Results[key(inGuest("lab", writeScript, "/etc/ws/values.yml", "0600"))] = effecttest.Result{}
	changes, err := p.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v, want the push", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) != 1 || m.Inputs[0] != p.After {
		t.Errorf("the guest's copy = %q, want %q", m.Inputs, p.After)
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
