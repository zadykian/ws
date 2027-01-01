package values

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// machineWith returns a machine whose servers/ holds a values.yml in each directory named.
func machineWith(names ...string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs[dirPath] = 0o755
	for _, n := range names {
		m.Dirs[dirPath+"/"+n] = 0o755
		m.Files[ServerPath(dirPath, n)] = nil
	}
	return m
}

func TestIsName(t *testing.T) {
	t.Parallel()
	for s, want := range map[string]bool{
		"srv": true, "a": true, "hub-2": true, "abcdefghijkl": true,
		"first": true, "key": true, "nano": true, "backup": true, "fleet": true, "default": true,
		"direct": false, "local": false, "locale": true, "lab-": false, "a-": false, "a--b": true,
		"": false, "Lab": false, "1hub": false, "-hub": false, "hub_2": false, "abcdefghijklm": false,
		"dev": false, "app": false, "net": false, "ws": false, "ck": false, "xn--p1ai": false,
		"lab": true, "home": true, "lan": true, "corp": true, "internal": true, "github": true, "dev-2": true,
	} {
		if got := IsName(s); got != want {
			t.Errorf("IsName(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestIsHostAlias(t *testing.T) {
	t.Parallel()
	for s, want := range map[string]bool{
		"host.srv": true, "host.hub-2": true,
		"srv": false, "host.": false, "host.local": false, "host.dev": false, "main.srv": false, "host.srv.x": false, "hostws": false,
	} {
		if got := IsHostAlias(s); got != want {
			t.Errorf("IsHostAlias(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestServersListsTheDirectoriesThatHoldAServerFile(t *testing.T) {
	t.Parallel()
	m := machineWith("srv", "hub")
	m.Dirs[dirPath+"/.git"] = 0o755
	m.Files[ServerPath(dirPath, ".git")] = nil
	m.Dirs[dirPath+"/empty"] = 0o755
	m.Files[dirPath+"/notes"] = nil
	got, err := Servers(m, dirPath)
	if err != nil || strings.Join(got, ",") != "hub,srv" {
		t.Errorf("Servers = %v, %v; want hub, srv", got, err)
	}
}

func TestServersFindsNoneWithNoDirectory(t *testing.T) {
	t.Parallel()
	got, err := Servers(effecttest.NewMachine(), dirPath)
	if err != nil || len(got) != 0 {
		t.Errorf("Servers = %v, %v; want none", got, err)
	}
}

func TestServersRefusesABadNameThatHoldsAServerFile(t *testing.T) {
	t.Parallel()
	_, err := Servers(machineWith("Lab"), dirPath)
	want := dirPath + "/Lab is not a server's name: " + NameForm
	if err == nil || err.Error() != want {
		t.Errorf("Servers error = %v, want %q", err, want)
	}
	m := machineWith("srv")
	m.Dirs[dirPath+"/Lab"] = 0o755
	if got, err := Servers(m, dirPath); err != nil || len(got) != 1 {
		t.Errorf("Servers = %v, %v; a bad name with no values.yml is not a server", got, err)
	}
}
func TestPickTakesTheOneServerOrTheNamedOne(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		names []string
		flag  string
		want  string
	}{
		{[]string{"hub"}, "", "hub"},
		{[]string{"hub"}, "hub", "hub"},
		{[]string{"hub", "srv"}, "srv", "srv"},
	} {
		got, err := Pick(machineWith(tc.names...), dirPath, tc.flag)
		if err != nil || got != tc.want {
			t.Errorf("Pick(%v, %q) = %q, %v; want %q", tc.names, tc.flag, got, err, tc.want)
		}
	}
}

func TestPickRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		names []string
		flag  string
		want  string
	}{
		{nil, "Lab", "--server Lab is not a server's name: " + NameForm},
		{[]string{"hub", "srv"}, "lab", "no server named lab in " + dirPath + ", which holds hub and srv"},
		{nil, "lab", "no server named lab in " + dirPath + ", which holds none"},
		{nil, "", "no server in " + dirPath + ": add one by ws macos servers add NAME"},
		{[]string{"hub", "lab", "srv"}, "", "several servers in " + dirPath + ", hub, lab and srv: name one by --server"},
		{[]string{"hub", "srv"}, "", "several servers in " + dirPath + ", hub and srv: name one by --server"},
	} {
		_, err := Pick(machineWith(tc.names...), dirPath, tc.flag)
		if err == nil || err.Error() != tc.want {
			t.Errorf("Pick(%v, %q) error = %v, want %q", tc.names, tc.flag, err, tc.want)
		}
	}
}
