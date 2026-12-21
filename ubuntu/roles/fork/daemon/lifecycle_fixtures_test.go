package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// copying is the fake machine, whose incus copy answers whatever its flags. Its list then shows
// after, as Incus holds the fork once the copy is over.
type copying struct {
	*effecttest.Machine
	copyErr error
	after   []byte
	copies  [][]string
}

func (c *copying) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name == "incus" && len(args) > 0 && args[0] == "copy" {
		c.copies = append(c.copies, args)
		c.Calls = append(c.Calls, "run incus copy")
		if c.copyErr == nil && c.after != nil {
			c.Results[listCommand] = effecttest.Result{Out: c.after}
		}
		return nil, c.copyErr
	}
	return c.Machine.Run(ctx, name, args...)
}

// devices are an instance's own devices, as the incus role gives a guest. They are its NIC, disk,
// GPU, Docker, claude and history volumes, and a proxy a handle. dir is the directory its sockets
// lead to, and id the id that its proxies run as.
func devices(name, dir string, id int, addr string) map[string]map[string]string {
	out := map[string]map[string]string{
		"eth0":                {"type": "nic", "network": "incusbr0", "host_name": "ws-" + name, "ipv4.address": addr},
		"root":                {"type": "disk", "path": "/", "pool": "ws", "size": "24GiB"},
		"gpu":                 {"type": "gpu", "vendorid": "10de"},
		handles.DockerDevice:  {"type": "disk", "pool": "ws", "source": handles.DockerVolume(name), "path": "/var/lib/docker"},
		handles.ClaudeDevice:  {"type": "disk", "pool": "ws", "source": handles.ClaudeVolume(name), "path": handles.ClaudeDir},
		handles.HistoryDevice: {"type": "disk", "pool": "ws", "source": handles.HistoryVolume(name), "path": handles.HistoryDir},
	}
	for _, h := range handles.All() {
		dev := map[string]string{}
		for k, v := range h.Proxy(dir, id) {
			dev[k] = fmt.Sprint(v)
		}
		out[h.Device] = dev
	}
	return out
}

// instanceList is incus list's JSON of the instances.
func instanceList(t *testing.T, all ...Instance) []byte {
	t.Helper()
	data, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// guestA is the listed guest a, at 10.99.0.10, with its id 900001.
func guestA() Instance {
	devs := devices("a", "/run/ws/guests/a", 900001, "10.99.0.10")
	return Instance{Name: "a", Status: "Running", Profiles: []string{"ws"},
		Config:  map[string]string{KeyID: "900001", "limits.cpu": "4", "limits.memory": "8GiB"},
		Devices: devs, ExpandedDevices: devs}
}

// guestB is the listed guest b, with its id 900009.
func guestB() Instance {
	b := guestA()
	b.Name, b.Config = "b", map[string]string{KeyID: "900009"}
	return b
}

// removable gives the machine the removal of each fork.
func removable(m *copying, names ...string) {
	for _, n := range names {
		m.Results["incus delete --force "+n] = effecttest.Result{}
		m.Results["rm -rf -- /run/ws/guests/"+n] = effecttest.Result{}
	}
}

// lifecycleHost is a service over the copying machine, with the bridge 10.99.0.1/24 and a's
// address reserved.
func lifecycleHost(t *testing.T) (*Service, *copying, *fakeListen) {
	t.Helper()
	m := &copying{Machine: effecttest.NewMachine()}
	f := &fakeListen{}
	svc := service(t, m.Machine, f)
	svc.M = m
	svc.limits = Limits{Running: 4, Total: 8, Depth: 3, Bridge: netip.MustParsePrefix("10.99.0.1/24"), Reserved: []netip.Addr{netip.MustParseAddr("10.99.0.10")}}
	svc.Now = func() time.Time { return stampAt }
	m.Results["incus config set a-2 "+KeyStopped+"=2026-12-05T11:00:00Z"] = effecttest.Result{}
	m.Results[stopWrite("a-2", stampAt)] = effecttest.Result{}
	return svc, m, f
}

// stopWrite is the command line that keeps a stop of a fork found clean, where the check and the
// stop fell at the time at.
func stopWrite(name string, at time.Time) string {
	stamp := at.UTC().Format(time.RFC3339Nano)
	return "incus config set " + name + " " + KeyGuard + `={"at":"` + stamp + `","clean":true} ` + KeyStopped + "=" + stamp
}

// stampAt is the time of the lifecycle's stamps, an hour past forkOf's birth.
var stampAt = time.Date(2026, 12, 5, 11, 0, 0, 0, time.UTC)

// forkOf is the fork a-2 of a, with id 900007, as a create names it.
var forkOf = Fork{Name: "a-2", ID: 900007, Parent: "a", Label: "fix", Born: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC), Dir: "/src"}

// copyResults gives the machine the answers of a create of a-2 that goes well.
func copyResults(t *testing.T, m *copying) {
	t.Helper()
	a := guestA()
	fork := Instance{Name: "a-2", Status: "Stopped", Profiles: []string{handles.ForkProfile}, Config: map[string]string{KeyID: "900007", KeyParent: "a"}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, a)}
	m.after = instanceList(t, a, fork)
	m.Results["incus storage volume get ws a-docker size"] = effecttest.Result{Out: []byte("8GiB\n")}
	m.Results["incus storage volume create ws a-2-docker size=8GiB zfs.reserve_space=false"] = effecttest.Result{}
	m.Results["incus file push --uid 0 --gid 0 --mode 0444 - a-2/etc/machine-id"] = effecttest.Result{}
	m.Results["incus file push --uid 0 --gid 0 --mode 0444 - a-2/etc/ws/fork"] = effecttest.Result{}
	m.Results["incus file push --uid 0 --gid 0 --mode 0444 - a-2/root/.claude/rules/ws-fork.md"] = effecttest.Result{}
	m.Results["incus storage volume set ws container/a-2 zfs.reserve_space=false"] = effecttest.Result{}
	m.Results["incus config device set a-2 root size=24GiB"] = effecttest.Result{}
	m.Results["incus config set a-2 user.ws.born=2026-12-05T10:00:00Z"] = effecttest.Result{}
	removable(m, "a-2")
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{Out: []byte("a-docker\na-2-docker\n")}
	m.Results["incus storage volume delete ws a-2-docker"] = effecttest.Result{}
	mountResults(m.Machine, "a-2", 900007, "a")
}

func nodeOf(i Instance) Node {
	return Node{Name: i.Name, Status: i.Status, State: ParseState(i.Config), Devices: i.Devices}
}

// readyLine is the start of the command line that waits for the boot of the fork name.
func readyLine(name string) string {
	return "incus exec " + name + " -- sh -c systemctl is-system-running --wait"
}

// called reports the index of the first call that starts with prefix, or -1.
func called(calls []string, prefix string) int {
	return slices.IndexFunc(calls, func(c string) bool { return strings.HasPrefix(c, prefix) })
}

// callsWith returns the rest of each call that starts with prefix, in order.
func callsWith(calls []string, prefix string) []string {
	var out []string
	for _, c := range calls {
		if rest, ok := strings.CutPrefix(c, prefix); ok {
			out = append(out, rest)
		}
	}
	return out
}

// forkDir is the directory of a-2 under the service's.
func forkDir(svc *Service) string { return filepath.Join(svc.Dir, "a-2") }
