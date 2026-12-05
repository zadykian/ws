package incus

import (
	"maps"
	"strconv"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// gitProxyJSON is lab's two devices of the git proxy as Incus lists them, whose values are all text.
const gitProxyJSON = `"git-proxy-gh":{"type":"proxy","bind":"instance","listen":"unix:/var/lib/ws/handles/git-proxy-gh.sock",` +
	`"connect":"unix:/run/ws/guests/lab/git-proxy-gh.sock","uid":"0","gid":"0","mode":"0600","security.uid":"900001","security.gid":"900001"},` +
	`"git-proxy-git":{"type":"proxy","bind":"instance","listen":"tcp:127.0.0.1:14380",` +
	`"connect":"unix:/run/ws/guests/lab/git-proxy-git.sock","security.uid":"900001","security.gid":"900001"}`

// Each guest reaches its own git proxy by two devices, gh's socket and git's loopback port. Each
// connects to a socket of its own in the guest's directory on the host, as the guest's id. gh's
// socket in the guest is root's alone.
func TestAGuestsGitProxyDevicesConnectToItsOwnDirectoryAsItsID(t *testing.T) {
	dev := values.Guest{Name: "dev", Address: "10.100.0.11", CPU: 2, Memory: "4GiB", Disk: "100GiB", Docker: "100GiB"}
	for _, c := range []struct {
		guest values.Guest
		id    string
	}{{lab, "900002"}, {dev, "900003"}} {
		m := effecttest.NewMachine()
		m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
		m.Results["incus launch local:"+guestAlias+" "+c.guest.Name] = effecttest.Result{}
		id, _ := strconv.Atoi(c.id)
		changes, err := Guest(m, slotted(t, c.guest), id, false, guestAlias).Plan(t.Context())
		if err != nil || len(changes) != 1 {
			t.Fatalf("%s: changes = %v, err = %v", c.guest.Name, changes, err)
		}
		if err := changes[0].Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
		var guest struct {
			Devices map[string]map[string]string `yaml:"devices"`
		}
		if err := yaml.Unmarshal([]byte(m.Inputs[0]), &guest); err != nil {
			t.Fatal(err)
		}
		dir := "unix:/run/ws/guests/" + c.guest.Name + "/"
		want := map[string]map[string]string{
			"git-proxy-gh": {
				"type": "proxy", "bind": "instance", "listen": "unix:" + handles.GitProxyGH.Socket, "connect": dir + "git-proxy-gh.sock",
				"uid": "0", "gid": "0", "mode": "0600", "security.uid": c.id, "security.gid": c.id,
			},
			"git-proxy-git": {
				"type": "proxy", "bind": "instance", "listen": "tcp:" + handles.GitProxyGit.Port, "connect": dir + "git-proxy-git.sock",
				"security.uid": c.id, "security.gid": c.id,
			},
		}
		for name, w := range want {
			if got := guest.Devices[name]; !maps.Equal(got, w) {
				t.Errorf("%s: devices.%s = %v, want %v", c.guest.Name, name, got, w)
			}
		}
	}
}

// aptCacheJSON is lab's device of the apt cache as Incus lists it, whose values are all text.
const aptCacheJSON = `"apt-cache":{"type":"proxy","bind":"instance","listen":"tcp:127.0.0.1:3142",` +
	`"connect":"unix:/run/ws/guests/lab/apt-cache.sock","security.uid":"900001","security.gid":"900001"}`

// Each guest reaches the host's apt cache by a port on its loopback. The device connects to a socket
// of its own in the guest's directory as the guest's id, and holds no uid, gid or mode: a port takes none.
func TestAGuestsAptCacheDeviceConnectsToItsOwnDirectoryAsItsID(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" "+lab.Name] = effecttest.Result{}
	changes, err := Guest(m, slotted(t, lab), 900002, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	var guest struct {
		Devices map[string]map[string]string `yaml:"devices"`
	}
	if err := yaml.Unmarshal([]byte(m.Inputs[0]), &guest); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"type": "proxy", "bind": "instance", "listen": "tcp:" + handles.AptCache.Port,
		"connect": "unix:/run/ws/guests/lab/apt-cache.sock", "security.uid": "900002", "security.gid": "900002",
	}
	if got := guest.Devices["apt-cache"]; !maps.Equal(got, want) {
		t.Errorf("devices.apt-cache = %v, want %v", got, want)
	}
}
