package tailscale

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
)

// The client's two reads, as the fake machine names them.
const (
	statusCmd = binary + " status --json"
	prefsCmd  = binary + " debug prefs"
)

// statusJSON is the client's status in a state, with the tags of the node itself.
func statusJSON(state string, tags ...string) []byte {
	t := ""
	if len(tags) > 0 {
		t = `, "Tags": ["` + strings.Join(tags, `", "`) + `"]`
	}
	return []byte(`{"Version": "1.106.4", "BackendState": "` + state + `", "Self": {"HostName": "h"` + t + `}}`)
}

// exitJSON are the routes that --advertise-exit-node adds, as the prefs list them.
const exitJSON = `"0.0.0.0/0", "::/0"`

// prefsJSON is the client's prefs, which hold a made-up key's block too, as the real output does.
func prefsJSON(netfilter int, dns, routes bool, apply string) []byte {
	b := func(v bool) string {
		if v {
			return "true"
		}
		return "false"
	}
	return []byte(`{"ControlURL": "https://login.tailscale.com", "RouteAll": ` + b(routes) + `, "CorpDNS": ` + b(dns) +
		`, "NetfilterMode": ` + strconv.Itoa(netfilter) + `, "NoSNAT": false, "AdvertiseRoutes": ["0.0.0.0/0", "::/0"], "AdvertiseTags": ["tag:ws-host"], "AutoUpdate": {"Check": true, "Apply": ` +
		apply + `}, "Config": {"PrivateNodeKey": "privkey:made-up-node-key"}}`)
}

// prefsWith is the settled prefs with the two route settings said by the text, as `"NoSNAT": false`.
// The settled prefs advertise the exit node alone.
func prefsWith(routes string) []byte {
	return []byte(strings.Replace(string(prefsJSON(0, false, false, "false")), `"NoSNAT": false, "AdvertiseRoutes": [`+exitJSON+`]`, routes, 1))
}

// nodeMachine is a machine with the client, in a state, with the prefs.
func nodeMachine(state []byte, prefs []byte) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files[binary] = []byte("tailscale")
	m.Results[statusCmd] = effecttest.Result{Out: state}
	m.Results[prefsCmd] = effecttest.Result{Out: prefs}
	m.Files[Mark] = []byte(markText)
	return m
}

func TestReadsAMissingClientAsAnEmptyNode(t *testing.T) {
	t.Parallel()
	n, err := read(t.Context(), effecttest.NewMachine())
	if err != nil || n.installed {
		t.Errorf("read = %+v, %v; want a node with no client", n, err)
	}
	if d := n.differences(nil); len(d) != 1 || d[0] != "tailscale is not installed" {
		t.Errorf("differences = %q", d)
	}
}

func TestReadsALoggedOutNodeThatExitsNonZero(t *testing.T) {
	t.Parallel()
	m := nodeMachine(statusJSON("NeedsLogin"), prefsJSON(2, true, false, `"unset"`))
	m.Results[statusCmd] = effecttest.Result{Out: statusJSON("NeedsLogin"), Err: errors.New("exit status 1")}
	n, err := read(t.Context(), m)
	if err != nil || n.joined() {
		t.Fatalf("read = %+v, %v; want a node that is not joined", n, err)
	}
	if d := n.differences(nil); len(d) != 1 || !strings.Contains(d[0], "NeedsLogin") {
		t.Errorf("differences = %q, want the state", d)
	}
}

func TestAClientThatGivesNoJSONFailsWithNoOutput(t *testing.T) {
	t.Parallel()
	m := nodeMachine([]byte("privkey:made-up-leak not json"), prefsJSON(0, false, false, "false"))
	_, err := read(t.Context(), m)
	if err == nil || strings.Contains(err.Error(), "made-up-leak") {
		t.Errorf("err = %v, want a failure that holds no output", err)
	}
	m.Results[statusCmd] = effecttest.Result{Out: []byte("privkey:made-up-leak not json"), Err: errors.New("exit status 1")}
	if _, err = read(t.Context(), m); err == nil || err.Error() != "tailscale status: exit status 1" {
		t.Errorf("exit: err = %v, want the run's error alone", err)
	}
	m = nodeMachine(statusJSON("Running", tailnet.HostTag), []byte("privkey:made-up-leak"))
	_, err = read(t.Context(), m)
	if err == nil || strings.Contains(err.Error(), "made-up-leak") {
		t.Errorf("prefs: err = %v, want a failure that holds no output", err)
	}
}

func TestPrefsThatLackASettingFail(t *testing.T) {
	t.Parallel()
	m := nodeMachine(statusJSON("Running", tailnet.HostTag), []byte(`{"AdvertiseTags": ["tag:ws-host"]}`))
	if _, err := read(t.Context(), m); err == nil {
		t.Error("prefs without CorpDNS, RouteAll or NetfilterMode read as settled")
	}
	m = nodeMachine(statusJSON("Running", tailnet.HostTag), []byte(`{"CorpDNS": false, "RouteAll": false}`))
	if _, err := read(t.Context(), m); err == nil || !strings.Contains(err.Error(), "NetfilterMode") {
		t.Errorf("prefs without NetfilterMode: err = %v, want a refusal that names it", err)
	}
}

// Each setting that differs, alone, makes the node differ, and a node of the role's settings does not.
func TestDifferencesAreOneForEachSetting(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		prefs []byte
		want  string
	}{
		"netfilter":      {prefsJSON(2, false, false, "false"), "netfilter is on"},
		"dns":            {prefsJSON(0, true, false, "false"), "the tailnet's DNS is on"},
		"routes":         {prefsJSON(0, false, true, "false"), "the tailnet's routes are on"},
		"auto-update":    {prefsJSON(0, false, false, `"unset"`), "auto-update is not off"},
		"auto-update on": {prefsJSON(0, false, false, "true"), "auto-update is not off"},
		"snat off":       {prefsWith(`"NoSNAT": true, "AdvertiseRoutes": [` + exitJSON + `]`), "snat-subnet-routes is off"},
		"other routes":   {prefsWith(`"NoSNAT": false, "AdvertiseRoutes": ["10.99.24.0/21", ` + exitJSON + `]`), "the advertised routes are others"},
		"no exit node":   {prefsWith(`"NoSNAT": false, "AdvertiseRoutes": null`), "the advertised routes are others"},
	} {
		n, err := read(t.Context(), nodeMachine(statusJSON("Running", tailnet.HostTag), c.prefs))
		if err != nil {
			t.Fatal(err)
		}
		if d := n.differences(nil); len(d) != 1 || d[0] != c.want {
			t.Errorf("%s: differences = %q, want %q", name, d, c.want)
		}
	}
	n, _ := read(t.Context(), nodeMachine(statusJSON("Running", tailnet.HostTag), prefsJSON(0, false, false, "false")))
	if d := n.differences(nil); len(d) != 0 {
		t.Errorf("a node of the role's settings differs: %q", d)
	}
}

func TestANodeWithNoTagOrAnotherDiffers(t *testing.T) {
	t.Parallel()
	for _, tags := range [][]string{nil, {"tag:other"}} {
		n, err := read(t.Context(), nodeMachine(statusJSON("Running", tags...), prefsJSON(0, false, false, "false")))
		if err != nil {
			t.Fatal(err)
		}
		if d := n.differences(nil); len(d) != 1 || !strings.Contains(d[0], tailnet.HostTag) {
			t.Errorf("tags %q: differences = %q, want the tag", tags, d)
		}
	}
}
