package values

import (
	"strings"
	"testing"
)

// sibling returns a server lab whose file holds the keys. Lab sits at slot 15 where they name none
// and are not empty, so that a row clashes on the keys it names alone.
func sibling(keys string) []Sibling {
	if keys != "" && !strings.Contains(keys, "WS_SLOT") {
		keys = Text("WS_SLOT", "15") + keys
	}
	c, _ := Parse(keys)
	return []Sibling{{Name: "lab", File: ServerPath(dirPath, "lab"), Conf: c}}
}

func TestClashesRefuseWhatTwoServersCannotShare(t *testing.T) {
	for name, tc := range map[string]struct{ own, theirs, want string }{
		"same slot":            {Text("WS_SLOT", "1"), Text("WS_SLOT", "1"), "WS_SLOT=1 is server lab's too: give each server its own"},
		"no line is 0":         {Text("WS_TARGET", "lan"), Text("WS_SLOT", "0"), "WS_SLOT=0 is server lab's too: give each server its own"},
		"same port":            {Text("WS_TARGET", "cloud", "WS_REMOTE", "r.example", "WS_REMOTE_SSH_PORT", "22022", "WS_SLOT", "1"), Text("WS_TARGET", "cloud", "WS_REMOTE", "r.example", "WS_REMOTE_SSH_PORT", "22022"), "WS_REMOTE_SSH_PORT=22022 is server lab's too, behind WS_REMOTE r.example: give each server its own"},
		"same in another case": {Text("WS_TARGET", "cloud", "WS_REMOTE", "R.Example", "WS_REMOTE_SSH_PORT", "22022", "WS_SLOT", "1"), Text("WS_TARGET", "cloud", "WS_REMOTE", "r.example", "WS_REMOTE_SSH_PORT", "22022"), "WS_REMOTE_SSH_PORT=22022 is server lab's too, behind WS_REMOTE R.Example: give each server its own"},
		"default port":         {Text("WS_TARGET", "cloud", "WS_REMOTE", "r.example", "WS_SLOT", "1"), Text("WS_TARGET", "cloud", "WS_REMOTE", "r.example", "WS_REMOTE_SSH_PORT", "22"), "WS_REMOTE_SSH_PORT=22 is server lab's too, behind WS_REMOTE r.example: give each server its own"},
		"second cable":         {Text("WS_CABLE_SERVICE", "USB LAN"), Text("WS_CABLE_SERVICE", "Thunderbolt Ethernet"), "WS_CABLE_SERVICE is server lab's too: set it for one server alone"},
	} {
		got := clashes(parse(t, tc.own), sibling(tc.theirs))
		if len(got) != 1 || !strings.Contains(got[0].Msg, tc.want) {
			t.Errorf("%s: clashes = %+v, want %q", name, got, tc.want)
		}
	}
}

func TestClashesAllowTheServersOfEachTargetAndOfTwoServersOfOne(t *testing.T) {
	lan := Text("WS_TARGET", "lan")
	cloud := Text(
		"WS_SLOT", "1",
		"WS_TARGET", "cloud",
		"WS_REMOTE_SSH_PORT", "22",
		"WS_REMOTE", "198.51.100.7",
	)
	// Each second server holds its placed slot and port: two machines on the LAN and two cloud VMs.
	lan2 := Text("WS_SLOT", "3", "WS_TARGET", "lan")
	cloud2 := Text(
		"WS_SLOT", "4",
		"WS_TARGET", "cloud",
		"WS_REMOTE_SSH_PORT", "22",
		"WS_REMOTE", "198.51.100.8",
	)
	for _, pair := range [][2]string{{lan, cloud}, {lan, lan2}, {cloud, cloud2}} {
		for _, order := range [][2]string{pair, {pair[1], pair[0]}} {
			if got := clashes(parse(t, order[0]), sibling(order[1])); len(got) != 0 {
				t.Errorf("%q beside %q: clashes = %+v, want none", order[0], order[1], got)
			}
		}
	}
}

// vpn returns a file's ikeward keys.
func vpn(dns, domains string) string {
	return Text("WS_IKEWARD_DNS", dns, "WS_IKEWARD_DOMAINS", domains, "WS_IKEWARD_FLOORS", "10.20.0.0/16 10.30.0.0/16")
}

func TestClashesRefuseTwoVPNs(t *testing.T) {
	got := clashes(parse(t, vpn("10.20.0.53", "a.test")), sibling(vpn("10.30.0.53", "b.test")))
	want := "WS_IKEWARD_DNS is server lab's too: set the ikeward keys for one server alone"
	if len(got) != 1 || !strings.Contains(got[0].Msg, want) {
		t.Errorf("clashes = %+v, want %q", got, want)
	}
}

func TestClashesAllowAVPNBesideAServerWithNone(t *testing.T) {
	if got := clashes(parse(t, vpn("10.20.0.53", "a.test")), sibling(Text("WS_SLOT", "1"))); len(got) != 0 {
		t.Errorf("clashes = %+v, want none", got)
	}
}

func TestClashesIgnoreAServerWithNoKeys(t *testing.T) {
	if got := clashes(parse(t, Text("WS_SLOT", "1")), sibling("")); len(got) != 0 {
		t.Errorf("clashes = %+v, want none", got)
	}
}

// parse returns the server's file's keys, which the test means to hold no refusal.
func parse(t *testing.T, keys string) Conf {
	c, errs := Parse(keys + "\n")
	if len(errs) > 0 {
		t.Fatalf("Parse(%q) = %+v", keys, errs)
	}
	return c
}

func TestClashesAllowTwoCloudHostsBehindOneRemoteAtTwoPorts(t *testing.T) {
	a := Text("WS_TARGET", "cloud", "WS_REMOTE", "r.example", "WS_REMOTE_SSH_PORT", "22022", "WS_SLOT", "1")
	b := Text("WS_TARGET", "cloud", "WS_REMOTE", "r.example", "WS_REMOTE_SSH_PORT", "22023")
	if got := clashes(parse(t, a), sibling(b)); len(got) != 0 {
		t.Errorf("clashes = %+v, want none", got)
	}
}
