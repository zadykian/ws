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

// way is the lines of a server's public address and port, which every server's file holds.
func way(address, port string) string {
	return Text("WS_PUBLIC_ADDRESS", address, "WS_PUBLIC_SSH_PORT", port)
}

func TestClashesRefuseWhatTwoServersCannotShare(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ own, theirs, want string }{
		"same slot":                    {Text("WS_SLOT", "1") + way("a.example", "22"), Text("WS_SLOT", "1") + way("b.example", "22"), "WS_SLOT=1 is server lab's too: give each server its own"},
		"no line is 0":                 {Text("WS_TARGET", "lan") + way("a.example", "22"), Text("WS_SLOT", "0") + way("b.example", "22"), "WS_SLOT=0 is server lab's too: give each server its own"},
		"same port":                    {Text("WS_TARGET", "cloud", "WS_SLOT", "1") + way("r.example", "22022"), Text("WS_TARGET", "cloud") + way("r.example", "22022"), "WS_PUBLIC_SSH_PORT=22022 is server lab's too, behind WS_PUBLIC_ADDRESS r.example: give each server its own"},
		"same in another case":         {Text("WS_TARGET", "cloud", "WS_SLOT", "1") + way("R.Example", "22022"), Text("WS_TARGET", "cloud") + way("r.example", "22022"), "WS_PUBLIC_SSH_PORT=22022 is server lab's too, behind WS_PUBLIC_ADDRESS R.Example: give each server its own"},
		"two home servers at one port": {Text("WS_SLOT", "1") + way("203.0.113.7", "22022"), way("203.0.113.7", "22022"), "WS_PUBLIC_SSH_PORT=22022 is server lab's too, behind WS_PUBLIC_ADDRESS 203.0.113.7: give each server its own"},
	} {
		got := clashes(parse(t, tc.own), sibling(tc.theirs))
		if len(got) != 1 || !strings.Contains(got[0].Msg, tc.want) {
			t.Errorf("%s: clashes = %+v, want %q", name, got, tc.want)
		}
	}
}

func TestClashesAllowTheServersOfEachTargetAndOfTwoServersOfOne(t *testing.T) {
	t.Parallel()
	lan := Text("WS_TARGET", "lan") + way("203.0.113.7", "22022")
	cloud := Text("WS_SLOT", "1", "WS_TARGET", "cloud") + way("198.51.100.7", "22")
	// Each second server holds its placed slot and port: two machines behind one router, and two
	// cloud VMs.
	lan2 := Text("WS_SLOT", "3", "WS_TARGET", "lan") + way("203.0.113.7", "22023")
	cloud2 := Text("WS_SLOT", "4", "WS_TARGET", "cloud") + way("198.51.100.8", "22")
	for _, pair := range [][2]string{{lan, cloud}, {lan, lan2}, {cloud, cloud2}} {
		for _, order := range [][2]string{pair, {pair[1], pair[0]}} {
			if got := clashes(parse(t, order[0]), sibling(order[1])); len(got) != 0 {
				t.Errorf("%q beside %q: clashes = %+v, want none", order[0], order[1], got)
			}
		}
	}
}

func TestClashesIgnoreAServerWithNoKeys(t *testing.T) {
	t.Parallel()
	if got := clashes(parse(t, Text("WS_SLOT", "1")+way("a.example", "22")), sibling("")); len(got) != 0 {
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

func TestClashesAllowTwoHostsBehindOnePublicAddressAtTwoPorts(t *testing.T) {
	t.Parallel()
	a := Text("WS_SLOT", "1") + way("203.0.113.7", "22022")
	b := way("203.0.113.7", "22023")
	if got := clashes(parse(t, a), sibling(b)); len(got) != 0 {
		t.Errorf("clashes = %+v, want none", got)
	}
}
