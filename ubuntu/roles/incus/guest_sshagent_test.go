package incus

import (
	"maps"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// sshAgentJSON is lab's ssh-agent device as Incus lists it, whose values are all text.
const sshAgentJSON = `"ssh-agent":{"type":"proxy","bind":"instance","listen":"unix:/var/lib/ws/handles/ssh-agent.sock",` +
	`"connect":"unix:/run/ws/guests/lab/ssh-agent.sock","uid":"0","gid":"0","mode":"0600","security.uid":"900001","security.gid":"900001"}`

// Each guest reaches the agent of its own key, by its own directory on the host, as its own id.
// Its socket in the guest is root's alone.
func TestAGuestsAgentConnectsToItsOwnDirectoryAsItsID(t *testing.T) {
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
		want := map[string]string{
			"type": "proxy", "bind": "instance", "listen": "unix:/var/lib/ws/handles/ssh-agent.sock",
			"connect": "unix:/run/ws/guests/" + c.guest.Name + "/ssh-agent.sock",
			"uid":     "0", "gid": "0", "mode": "0600", "security.uid": c.id, "security.gid": c.id,
		}
		if got := guest.Devices["ssh-agent"]; !maps.Equal(got, want) {
			t.Errorf("%s: devices.ssh-agent = %v, want %v", c.guest.Name, got, want)
		}
	}
}

// A guest's setup gets the .pub of its key from the host, before the setup that signs with it.
func TestAGuestsSetupTakesItsSigningPubFromTheHostFirst(t *testing.T) {
	steps := SetUp(effecttest.NewMachine(), values.Guest{Name: "lab"}, release, false, &effecttest.Out{})
	pub, setup := -1, -1
	for i, s := range steps {
		switch s := s.(type) {
		case Pushed:
			if s.To == "/root/.ssh/ws-sign.pub" {
				pub = i
				if want := (Pushed{M: s.M, Guest: "lab", From: "/var/lib/ws/keys/guests/lab/sign.pub", To: "/root/.ssh/ws-sign.pub",
					Mode: "0644", MadeBy: "state/ssh-agent-keys"}); s != want {
					t.Errorf("push = %+v, want %+v", s, want)
				}
			}
		case Setup:
			setup = i
		}
	}
	if pub < 0 || setup < pub {
		t.Errorf("the .pub's push at %d and the setup at %d, want the push first", pub, setup)
	}
}

// Every host makes a guest's key before its launch, so a missing .pub is a fault, which names the
// unit that makes it.
func TestAMissingSigningPubFailsTheSetupAndNamesItsUnit(t *testing.T) {
	p := Pushed{M: effecttest.NewMachine(), Guest: "lab", From: "/var/lib/ws/keys/guests/lab/sign.pub", To: "/root/.ssh/ws-sign.pub",
		Mode: "0644", MadeBy: "state/ssh-agent-keys"}
	if _, err := p.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "state/ssh-agent-keys") {
		t.Errorf("plan = %v, want an error that names state/ssh-agent-keys", err)
	}
}
