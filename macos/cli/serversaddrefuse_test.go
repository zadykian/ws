package cli

import (
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

// refusedAdd runs servers add with args on the fixture as change leaves it, and checks that it
// exits 1 with want in stderr, and writes no file.
func refusedAdd(t *testing.T, want string, change func(*effecttest.Machine), args ...string) {
	t.Helper()
	p, m := serverAddFixture(t)
	if change != nil {
		change(m)
	}
	if want == "this ws is" {
		p.Version = "devel"
	}
	status, stdout, stderr := runWs(p, append([]string{"macos", "servers", "add"}, args...)...)
	if status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("add %q: status %d, stderr %q; want 1 and %q", args, status, stderr, want)
	}
	for _, call := range m.Calls {
		if strings.HasPrefix(call, "write") {
			t.Errorf("add %q wrote: %s", args, call)
		}
	}
	if stdout != "" {
		t.Errorf("add %q printed %q", args, stdout)
	}
	if left := len(p.Console.(*clitest.Console).Passwords); left != 2 {
		t.Errorf("add %q asked for a password before it refused: %d of 2 left", args, left)
	}
}

func TestServersAddRefusesFlagsOfTheOtherTarget(t *testing.T) {
	t.Parallel()
	vol := []string{"--volume", "/Volumes/CIDATA"}
	way := []string{"--address", "203.0.113.7", "--port", "22022"}
	metal := append(append([]string{"--target", "metal"}, way...), vol...)
	cloud := []string{"--target", "cloud", "--address", "vm.example", "--port", "22"}
	need := "servers add needs --address and --port"
	for want, args := range map[string][]string{
		"Lab is not a server's name":                         append([]string{"Lab"}, metal...),
		"servers add needs --target, the server's kind":      append(append([]string{"lab"}, way...), vol...),
		"--target box is not metal or cloud":                 {"lab", "--target", "box"},
		"--target lan is not metal or cloud":                 append(append([]string{"lab", "--target", "lan"}, way...), vol...),
		need + ", the public address":                        append([]string{"lab", "--target", "metal"}, vol...),
		need:                                                 {"lab", "--target", "cloud", "--address", "vm.example"},
		need + ",":                                           append([]string{"lab", "--target", "metal", "--port", "22022"}, vol...),
		"--volume is the installer's":                        append(append([]string{"lab"}, cloud...), vol...),
		"--pool-source is a cloud VM's: pass --target cloud": append([]string{"lab", "--pool-source", "/dev/sdb"}, metal...),
		"--target metal needs --volume":                      append([]string{"lab", "--target", "metal"}, way...),
		"--address vm_1 is not a host name":                  {"lab", "--target", "cloud", "--address", "vm_1", "--port", "22"},
		"--port 0 is not a port": append([]string{"lab", "--target", "metal", "--port", "0", "--address", "203.0.113.7"},
			vol...),
		"--pool-source sdb is not a device's path": append(append([]string{"lab"}, cloud...), "--pool-source", "sdb"),
	} {
		refusedAdd(t, want, nil, args...)
	}
}

func TestServersAddRefusesTheRootUser(t *testing.T) {
	t.Parallel()
	p, _ := serverAddFixture(t)
	p.Euid = 0
	if status, _, stderr := runWs(p, "macos", "servers", "add", "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022"); status != 1 ||
		!strings.Contains(stderr, "run it as yourself, not root") {
		t.Errorf("status %d, stderr %q; want root's refusal", status, stderr)
	}
}

func TestServersAddRefusesAVolumeThatIsNotCIDATA(t *testing.T) {
	t.Parallel()
	answer := func(out []byte) func(*effecttest.Machine) {
		return func(m *effecttest.Machine) {
			m.Results["diskutil info -plist /Volumes/CIDATA"] = effecttest.Result{Out: out}
		}
	}
	not := "/Volumes/CIDATA is not a FAT volume labelled CIDATA"
	refusedAdd(t, not, answer(plist("hfs", "CIDATA")), "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	refusedAdd(t, not, answer(plist("msdos", "OTHER")), "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	refusedAdd(t, "cannot read diskutil's answer for /Volumes/CIDATA", answer([]byte("not a plist")),
		"lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	refusedAdd(t, "/Volumes/CIDATA/sub is inside volume CIDATA: pass its top, /Volumes/CIDATA", func(m *effecttest.Machine) {
		m.Results["diskutil info -plist /Volumes/CIDATA/sub"] = effecttest.Result{Out: plist("msdos", "CIDATA")}
	}, "lab", "--target", "metal", "--volume", "/Volumes/CIDATA/sub", "--address", "203.0.113.7", "--port", "22022")
	refusedAdd(t, "/Volumes/none is not a FAT volume labelled CIDATA", nil, "lab", "--target", "metal", "--volume", "/Volumes/none", "--address", "203.0.113.7", "--port", "22022")
}

func TestServersAddRefusesABuildOfNoRelease(t *testing.T) {
	t.Parallel()
	refusedAdd(t, "this ws is", nil, "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
}

func TestServersAddRefusesANameTheMacHolds(t *testing.T) {
	t.Parallel()
	refusedAdd(t, "server srv is the Mac's already: pass --rewrite to write its answers again", nil,
		"srv", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	refusedAdd(t, "no server named lab in /etc/ws/servers to write again: drop --rewrite", nil,
		"lab", "--rewrite", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
}

// Slot 0 is free in each case, so a rewrite that took it would pass every other check.
func TestServersAddRefusesToRewriteASlotThatDoesNotRead(t *testing.T) {
	t.Parallel()
	const file = "/etc/ws/servers/lab/values.yml"
	const mend = ": fix the file by hand, and set WS_SLOT there to the slot of the host's /etc/ws/values.yml"
	refused := func(want string, change func(*effecttest.Machine)) {
		refusedAdd(t, want+mend, change, "lab", "--rewrite", "--target", "metal", "--volume", "/Volumes/CIDATA",
			"--address", "203.0.113.7", "--port", "22022")
	}
	for text, want := range map[string]string{
		slotted("16"):                        `: WS_SLOT="16" is not a number from 0 to 15`,
		"WS_SLOT: 5\n" + slotted("6"):        ", line 2: WS_SLOT is set already, on line 1",
		"WS_SLOT: [5\n":                      ": not YAML: did not find expected ',' or ']': write one KEY: value a line",
		"\u00a0" + slotted("5"):              `, line 1: unknown key "\u00a0WS_SLOT"`,
		"<<: {WS_SLOT: [5]}\n":               ", line 1: the key is no text: write one KEY: value a line",
		"WS_PUBLIC_ADDRESS:\n  WS_SLOT: 5\n": ", line 1: WS_PUBLIC_ADDRESS takes one value, not a list or a table",
	} {
		refused("server lab: "+file+want, labAlone(text))
	}
	refused("server lab: open "+file+": permission denied", func(m *effecttest.Machine) {
		labAlone(slotted("5"))(m)
		m.Root[file] = effect.Attrs{Mode: 0o600}
	})
}

func TestServersAddRefusesWhatTheFleetRefuses(t *testing.T) {
	t.Parallel()
	server := func(name, text string) func(*effecttest.Machine) {
		return func(m *effecttest.Machine) {
			m.Files["/etc/ws/servers/"+name+"/values.yml"] = []byte(text)
			m.Dirs["/etc/ws/servers/"+name] = 0o755
		}
	}
	refusedAdd(t, "server hub: ", server("hub", values.Text("WS_SLOT", "99")), "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	// Each refused server is named, the last of them too.
	refusedAdd(t, "server lan: ", func(m *effecttest.Machine) {
		server("hub", values.Text("WS_SLOT", "99"))(m)
		server("lan", values.Text("WS_SLOT", "99"))(m)
	}, "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	refusedAdd(t, "every slot, 0 to 15, is a server's", func(m *effecttest.Machine) {
		for n := 1; n <= 15; n++ {
			server("s"+strconv.Itoa(n), slotted(strconv.Itoa(n)))(m)
		}
	}, "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	cloud := values.Text("WS_PUBLIC_ADDRESS", "vm.example", "WS_PUBLIC_SSH_PORT", "22")
	refusedAdd(t, "WS_PUBLIC_SSH_PORT=22 is server srv's too", func(m *effecttest.Machine) {
		m.Files["/etc/ws/servers/srv/values.yml"] = []byte(cloud)
	}, "lab", "--target", "cloud", "--address", "vm.example", "--port", "22")
}

func TestServersAddRefusesAPasswordBeforeItWrites(t *testing.T) {
	t.Parallel()
	for want, typed := range map[string][]string{
		"the two passwords differ: nothing is written":           {"one", "two"},
		"root's password is empty":                               {"", ""},
		"clitest: no password left":                              {},
		"password length exceeds 72 bytes: choose a shorter one": {strings.Repeat("a", 73), strings.Repeat("a", 73)},
	} {
		p, m := serverAddFixture(t)
		var pws [][]byte
		for _, pw := range typed {
			pws = append(pws, []byte(pw))
		}
		p.Console = &clitest.Console{Terminal: true, Passwords: pws}
		status, _, stderr := runWs(p, "macos", "servers", "add", "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
		if status != 1 || !strings.Contains(stderr, want) {
			t.Errorf("typed %q: status %d, stderr %q; want %q", typed, status, stderr, want)
		}
		for _, call := range m.Calls {
			if strings.HasPrefix(call, "write") {
				t.Errorf("typed %q wrote: %s", typed, call)
			}
		}
	}
}
