package daemon

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/tunnel/daemon/routing/routetest"
	"github.com/zadykian/ws/macos/roles/tunnel/daemon/settings"
)

// peerKey is ws's key in tunnel.conf, and macKey the Mac's own, each 32 equal bytes in base64.
const (
	peerKey = "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE="
	macKey  = "AgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgI="
)

// dir is the settings' directory the rig reads.
const dir = "/etc/ws/tunnel"

// paths are the daemon's files under dir.
var paths = settings.Paths{
	Conf: dir + "/tunnel.conf", Key: dir + "/private.key", Routes: dir + "/routes.d",
	State: "/var/run/ws-tunnel.state", Yield: "/var/run/ws-tunnel.yield",
}

var errTest = errors.New("no")

var t0 = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)

// fakeMachine answers each command from a table by its line, and with success where it has none. A
// mv moves a file. A Mac's routing table answers route where the table has no line for it, as
// success alone would pass an add that a Mac refuses.
type fakeMachine struct {
	*effecttest.Machine
	mu     sync.Mutex
	runs   []string
	table  map[string]effecttest.Result
	routes *routetest.Table
}

func (m *fakeMachine) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	line := strings.Join(append([]string{name}, args...), " ")
	m.runs = append(m.runs, line)
	if name == "mv" {
		m.Files[args[2]] = m.Files[args[1]]
		delete(m.Files, args[1])
	}
	r, scripted := m.table[line]
	if !scripted {
		r, _ = m.routes.Answer(name, args)
	}
	return r.Out, r.Err
}

// fakeDevice keeps what IpcSet takes and answers IpcGet with get.
type fakeDevice struct {
	sets []string
	get  string
}

func (d *fakeDevice) IpcGet() (string, error) { return d.get, nil }

func (d *fakeDevice) IpcSet(text string) error {
	d.sets = append(d.sets, text)
	return nil
}

// rig is a Daemon on fakes, with a clock the test moves and no timer that fires on its own.
type rig struct {
	*Daemon
	m   *fakeMachine
	dev *fakeDevice
	log *bytes.Buffer
	now time.Time
}

func newRig(conf string) *rig {
	m := &fakeMachine{Machine: effecttest.NewMachine(), table: map[string]effecttest.Result{}, routes: routetest.New()}
	m.Files[dir+"/private.key"] = []byte(macKey + "\n")
	m.Files[dir+"/tunnel.conf"] = []byte("WS_PUBLIC_KEY=" + peerKey + "\n" + conf)
	r := &rig{m: m, dev: &fakeDevice{}, log: &bytes.Buffer{}, now: t0}
	r.Daemon = New(m, r.dev, "utun4", paths, r.log)
	r.Now = func() time.Time { return r.now }
	return r
}

// play sends the events, then Stop, and runs the loop to its end.
func (r *rig) play(events ...Event) error {
	for _, e := range append(events, Stop) {
		r.Send(e)
	}
	return r.Run(context.Background())
}

// lines returns the log without its times.
func (r *rig) lines() []string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(r.log.String()), "\n") {
		if l != "" {
			out = append(out, l[len("2006-01-02 15:04:05 "):])
		}
	}
	return out
}
