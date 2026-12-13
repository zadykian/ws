package tailscale

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
)

// madeUpKey is a secret of the form, plainly made up.
const madeUpKey = "tskey-client-notARealIdXX-notARealSecretXXXXXXXXXXXXXXXXXXXXXX"

// The client's calls as the fake machine names them, for the node's two states.
const (
	upCall = "run " + binary + " up --auth-key=file:/run/ws-tailscale/authkey --advertise-tags=" + tailnet.HostTag + " --reset " +
		"--netfilter-mode=off --accept-dns=false --accept-routes=false --snat-subnet-routes=false --advertise-routes="
	setAuto = "run " + binary + " set --auto-update=false"
	setAll  = "run " + binary + " set --auto-update=false --netfilter-mode=off --accept-dns=false --accept-routes=false " +
		"--snat-subnet-routes=false --advertise-routes="
	rmDir = "root rm -rf -- /run/ws-tailscale"
)

// atUp is a machine that keeps what the key's file and its directory are as `tailscale up` runs, as
// the run removes them after.
type atUp struct {
	*effecttest.Machine
	file          string
	fileMode, dir fs.FileMode
}

func (m *atUp) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if len(args) > 0 && args[0] == "up" {
		m.file, m.fileMode, m.dir = string(m.Files[keyFile]), m.Modes[keyFile], m.Dirs[runDir]
	}
	return m.Machine.Run(ctx, name, args...)
}

func upOf(m effect.Machine, key string) (Up, *effecttest.Out) {
	out := &effecttest.Out{}
	return Up{M: m, Out: out, AuthKey: key}, out
}

func loggedOut() *effecttest.Machine {
	return nodeMachine(statusJSON("NeedsLogin"), prefsJSON(2, true, false, `"unset"`))
}

func settledNode() *effecttest.Machine {
	return nodeMachine(statusJSON("Running", tailnet.HostTag), prefsJSON(0, false, false, "false"))
}

func TestAuthKeyFrom(t *testing.T) {
	for in, want := range map[string]string{"": "", "  \n": "", madeUpKey + "\n": madeUpKey} {
		if got := AuthKeyFrom(func(k string) (string, bool) { return in, k == AuthKeyVar }); got != want {
			t.Errorf("AuthKeyFrom(%q) = %q; want %q", in, got, want)
		}
	}
	if got := AuthKeyFrom(func(string) (string, bool) { return "", false }); got != "" {
		t.Errorf("a run that sets no variable gives the key %q", got)
	}
}

// A run with no key plans no mark, and reads nothing.
func TestUpIsOffWithoutTheKey(t *testing.T) {
	m := loggedOut()
	delete(m.Files, Mark)
	u, out := upOf(m, "")
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 0 || len(m.Calls) != 0 {
		t.Errorf("plan = %v, %v, calls %q; want nothing and no call", changes, err, m.Calls)
	}
	if want := "say: tailscale up: the run holds no auth key, so the node stays unchanged"; !slices.Equal(out.Lines, []string{want}) {
		t.Errorf("said %q, want %q", out.Lines, want)
	}
}

func TestUpRefusesASecretOfAnotherShape(t *testing.T) {
	for _, key := range []string{"tskey-auth-abc", madeUpKey + "?ephemeral=true", madeUpKey + " x", "tskey-client-a&b"} {
		u, _ := upOf(loggedOut(), key)
		_, err := u.Plan(t.Context())
		if err == nil || !strings.Contains(err.Error(), AuthKeyVar) || strings.Contains(err.Error(), key) {
			t.Errorf("key %q: err = %v, want a refusal that names the input alone", key, err)
		}
	}
}

func TestUpJoinsWhereLoggedOut(t *testing.T) {
	m := loggedOut()
	m.Results[strings.TrimPrefix(upCall, "run ")] = effecttest.Result{}
	m.Results[strings.TrimPrefix(setAuto, "run ")] = effecttest.Result{}
	snoop := &atUp{Machine: m}
	u, _ := upOf(snoop, madeUpKey)
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if snoop.file != madeUpKey+"?ephemeral=false&preauthorized=true" {
		t.Errorf("the key's file held %q as up ran", snoop.file)
	}
	if snoop.fileMode != 0o600 || snoop.dir != 0o700 {
		t.Errorf("the file was %o and the directory %o, want 600 and 700", snoop.fileMode, snoop.dir)
	}
	if _, left := m.Files[keyFile]; left {
		t.Error("the key's file is left")
	}
	// The directory's removal before and after up, and auto-update last.
	order := []string{rmDir, upCall, rmDir, setAuto}
	var got []string
	for _, c := range m.Calls {
		if slices.Contains(order, c) {
			got = append(got, c)
		}
	}
	if !slices.Equal(got, order) {
		t.Errorf("calls %q, want the removal, up, the removal, then set for auto-update", m.Calls)
	}
}

// A Ctrl-C ends the context while up runs: the directory with the key still goes.
func TestUpRemovesTheKeyWhereTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	m := loggedOut()
	m.Results[strings.TrimPrefix(upCall, "run ")] = effecttest.Result{Err: errors.New("interrupted")}
	snoop := &endsAtUp{atUp: atUp{Machine: m}, cancel: cancel}
	u, _ := upOf(snoop, madeUpKey)
	changes, err := u.Plan(ctx)
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change", changes, err)
	}
	if err := changes[0].Apply(ctx); err == nil {
		t.Error("Apply = nil, want the failure of up")
	}
	if _, left := m.Dirs[runDir]; left || len(m.Files[keyFile]) != 0 {
		t.Errorf("left %v and the key's file", m.Dirs)
	}
	if last := snoop.ended[len(snoop.ended)-1]; last {
		t.Error("the directory was removed on the ended context")
	}
}

// endsAtUp ends the context as `tailscale up` starts, and records whether each root command ran
// on an ended context.
type endsAtUp struct {
	atUp
	cancel context.CancelFunc
	ended  []bool
}

func (m *endsAtUp) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if len(args) > 0 && args[0] == "up" {
		m.cancel()
	}
	return m.atUp.Run(ctx, name, args...)
}

func (m *endsAtUp) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	m.ended = append(m.ended, ctx.Err() != nil)
	return m.atUp.RunRoot(ctx, name, args...)
}

// A node that is up under the tag takes its settings by set, with no key and no file.
func TestUpSetsTheSettingsOfAJoinedNode(t *testing.T) {
	m := nodeMachine(statusJSON("Running", tailnet.HostTag), prefsJSON(2, true, true, `"unset"`))
	m.Results[strings.TrimPrefix(setAll, "run ")] = effecttest.Result{}
	u, _ := upOf(m, madeUpKey)
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, has := m.Files[keyFile]; has || slices.Contains(m.Calls, rmDir) || slices.Contains(m.Calls, upCall) {
		t.Errorf("calls %q, want set alone and no key file", m.Calls)
	}
	if !slices.Contains(m.Calls, setAll) {
		t.Errorf("calls %q, want %q", m.Calls, setAll)
	}
}

// A second run changes nothing: a node that holds every setting plans nothing, and needs no key's file.
func TestUpIsSettledWhenAllHold(t *testing.T) {
	m := settledNode()
	u, out := upOf(m, madeUpKey)
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 0 || len(out.Lines) != 0 {
		t.Errorf("plan = %v, %v, said %q; want nothing", changes, err, out.Lines)
	}
}

func TestUpIsDueWhereTheClientIsMissing(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[Mark] = []byte(markText)
	u, _ := upOf(m, madeUpKey)
	if changes, err := u.Plan(t.Context()); err != nil || len(changes) != 1 {
		t.Errorf("plan = %v, %v; want one change", changes, err)
	}
}

func TestAFailingUpStillRemovesTheDirectory(t *testing.T) {
	m := loggedOut()
	m.Results[strings.TrimPrefix(upCall, "run ")] = effecttest.Result{Err: errors.New("login failed for " + madeUpKey)}
	u, _ := upOf(m, madeUpKey)
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v", changes, err)
	}
	err = changes[0].Apply(t.Context())
	if err == nil || strings.Contains(err.Error(), madeUpKey) {
		t.Errorf("apply = %v, want a failure without the key", err)
	}
	if !slices.Contains(m.Calls, rmDir) || slices.Contains(m.Calls, setAuto) {
		t.Errorf("calls %q, want the directory removed and no set after a failure", m.Calls)
	}
}

// The key reaches the client by the file alone: no call, input, line or change holds it.
func TestTheKeyReachesNoCallNorOutput(t *testing.T) {
	m := loggedOut()
	m.Results[strings.TrimPrefix(upCall, "run ")] = effecttest.Result{}
	m.Results[strings.TrimPrefix(setAuto, "run ")] = effecttest.Result{}
	u, out := upOf(m, madeUpKey)
	changes, err := u.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	seen := strings.Join(m.Calls, "\n") + strings.Join(m.Inputs, "\n") + strings.Join(out.Lines, "\n") + changes[0].String()
	if strings.Contains(seen, "tskey-client-") || len(m.Inputs) != 0 {
		t.Errorf("a call, an input, a line or a headline holds the key: %q", seen)
	}
}

// A host with a slot advertises its /24, and keeps its replies unmasked: a guest sees the tailnet
// address of the device that reached it.
func TestUpAdvertisesTheHostsSlot(t *testing.T) {
	m := nodeMachine(statusJSON("Running", tailnet.HostTag), prefsJSON(0, false, false, "false"))
	call := setAll + "10.99.2.0/24"
	m.Results[strings.TrimPrefix(call, "run ")] = effecttest.Result{}
	u, _ := upOf(m, madeUpKey)
	u.Route = "10.99.2.0/24"
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change for the route", changes, err)
	}
	if got := changes[0].String(); !strings.Contains(got, "advertised routes") {
		t.Errorf("change %q, want the routes named", got)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, call) {
		t.Errorf("calls %q, want %q", m.Calls, call)
	}
}

// A settled node with the route holds, and a host that lost its slot takes the route away.
func TestUpSettlesOnTheRouteAndDropsOneThatIsGone(t *testing.T) {
	m := nodeMachine(statusJSON("Running", tailnet.HostTag), prefsWith(`"AdvertiseRoutes": ["10.99.2.0/24"], "NoSNAT": true`))
	u, _ := upOf(m, madeUpKey)
	u.Route = "10.99.2.0/24"
	if changes, err := u.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("the node holds the route: plan = %v, %v; want none", changes, err)
	}
	u.Route = ""
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), "advertised routes") {
		t.Errorf("the slot is gone: plan = %v, %v; want one change", changes, err)
	}
}

func TestUpSetsNoSNATWhereTheNodeMasquerades(t *testing.T) {
	m := nodeMachine(statusJSON("Running", tailnet.HostTag), prefsWith(`"AdvertiseRoutes": null, "NoSNAT": false`))
	u, _ := upOf(m, madeUpKey)
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), "masquerades") {
		t.Errorf("plan = %v, %v; want one change for the masquerade", changes, err)
	}
}
