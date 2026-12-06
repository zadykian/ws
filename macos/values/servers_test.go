package values

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const serversDirPath = "/h/.config/ws/servers"

// machineWith returns a machine whose servers/ holds a values.yml in each directory named.
func machineWith(names ...string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs[serversDirPath] = 0o755
	for _, n := range names {
		m.Dirs[serversDirPath+"/"+n] = 0o755
		m.Files[ServerPath(dirPath, n)] = nil
	}
	return m
}

func TestIsName(t *testing.T) {
	for s, want := range map[string]bool{
		"ws": true, "a": true, "box-2": true, "abcdefghijkl": true,
		"direct": false, "first": false, "key": false, "local": false, "first2": true, "locale": true,
		"": false, "Lab": false, "1box": false, "-box": false, "box_2": false, "abcdefghijklm": false,
	} {
		if got := IsName(s); got != want {
			t.Errorf("IsName(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestServersListsTheDirectoriesThatHoldAServerFile(t *testing.T) {
	m := machineWith("ws", "box")
	m.Dirs[serversDirPath+"/.git"] = 0o755
	m.Files[ServerPath(dirPath, ".git")] = nil
	m.Dirs[serversDirPath+"/empty"] = 0o755
	m.Files[serversDirPath+"/notes"] = nil
	got, err := Servers(m, dirPath)
	if err != nil || strings.Join(got, ",") != "box,ws" {
		t.Errorf("Servers = %v, %v; want box, ws", got, err)
	}
}

func TestServersFindsNoneWithNoDirectory(t *testing.T) {
	got, err := Servers(effecttest.NewMachine(), dirPath)
	if err != nil || len(got) != 0 {
		t.Errorf("Servers = %v, %v; want none", got, err)
	}
}

func TestServersRefusesABadNameThatHoldsAServerFile(t *testing.T) {
	_, err := Servers(machineWith("Lab"), dirPath)
	want := serversDirPath + "/Lab is not a server's name: " + NameForm + ": rename it"
	if err == nil || err.Error() != want {
		t.Errorf("Servers error = %v, want %q", err, want)
	}
	m := machineWith("ws")
	m.Dirs[serversDirPath+"/Lab"] = 0o755
	if got, err := Servers(m, dirPath); err != nil || len(got) != 1 {
		t.Errorf("Servers = %v, %v; a bad name with no values.yml is not a server", got, err)
	}
}
func TestPickTakesTheOneServerOrTheNamedOne(t *testing.T) {
	for _, tc := range []struct {
		names []string
		flag  string
		want  string
	}{
		{[]string{"box"}, "", "box"},
		{[]string{"box"}, "box", "box"},
		{[]string{"box", "ws"}, "ws", "ws"},
	} {
		got, err := Pick(machineWith(tc.names...), dirPath, tc.flag)
		if err != nil || got != tc.want {
			t.Errorf("Pick(%v, %q) = %q, %v; want %q", tc.names, tc.flag, got, err, tc.want)
		}
	}
}

func TestPickRefuses(t *testing.T) {
	for _, tc := range []struct {
		names []string
		flag  string
		want  string
	}{
		{nil, "Lab", "--server Lab is not a server's name: " + NameForm},
		{[]string{"box", "ws"}, "lab", "no server named lab in " + serversDirPath + ", which holds box and ws"},
		{nil, "lab", "no server named lab in " + serversDirPath + ", which holds none"},
		{nil, "", "no server in " + serversDirPath + ": write NAME/values.yml there, as macos/README.md says"},
		{[]string{"box", "lab", "ws"}, "", "several servers in " + serversDirPath + ", box, lab and ws: name one by --server"},
		{[]string{"box", "ws"}, "", "several servers in " + serversDirPath + ", box and ws: name one by --server"},
	} {
		_, err := Pick(machineWith(tc.names...), dirPath, tc.flag)
		if err == nil || err.Error() != tc.want {
			t.Errorf("Pick(%v, %q) error = %v, want %q", tc.names, tc.flag, err, tc.want)
		}
	}
}
