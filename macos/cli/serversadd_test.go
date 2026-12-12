package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	"golang.org/x/crypto/ssh"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

// addSum is a made-up SHA-256 of install.sh, as a release's build stamps one.
const addSum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// addPassword is the made-up console password that each test types twice.
const addPassword = "made-up console password"

const macBootstrapCall = "run mise -C /opt/ws/macos bootstrap --yes"

// plist is diskutil info -plist's answer for the volume at /Volumes/CIDATA.
func plist(fsType, name string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Bootable</key>
	<false/>
	<key>FilesystemName</key>
	<string>MS-DOS FAT32</string>
	<key>FilesystemType</key>
	<string>` + fsType + `</string>
	<key>Ejectable</key>
	<true/>
	<key>MountPoint</key>
	<string>/Volumes/CIDATA</string>
	<key>Partitions</key>
	<array>
		<dict><key>VolumeName</key><string>INNER</string></dict>
	</array>
	<key>VolumeName</key>
	<string>` + name + `</string>
</dict>
</plist>
`)
}

// serverAddFixture is a Mac with ws at slot 0, seward's login key, a CIDATA stick and a release's ws, at
// whose console the password is typed twice. It returns the key's fingerprint too.
func serverAddFixture(t *testing.T) (enginecli.Env, *effecttest.Machine, string) {
	t.Helper()
	m := effecttest.NewMachine()
	oneServer(m)
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	m.Files["/h/.ssh/ws-auth.pub"] = ssh.MarshalAuthorizedKey(key)
	m.Results["diskutil info -plist /Volumes/CIDATA"] = effecttest.Result{Out: plist("msdos", "CIDATA")}
	m.Results[strings.TrimPrefix(macBootstrapCall, "run ")] = effecttest.Result{}
	p := withEnv(fakeProcess(), map[string]string{"HOME": "/h"})
	p.Machine = m
	p.Version, p.InstallSum = "v0.13.0", addSum
	p.Console = &clitest.Console{Terminal: true, Passwords: [][]byte{[]byte(addPassword), []byte(addPassword)}}
	return p, m, ssh.FingerprintSHA256(key)
}

// hostValuesOf returns the values that the answers write to the host's /etc/ws/values.yml.
func hostValuesOf(t *testing.T, answers []byte, cloud bool) string {
	t.Helper()
	type machine struct {
		WriteFiles []struct{ Content string } `yaml:"write_files"`
		Hostname   string                     `yaml:"hostname"`
	}
	var doc struct {
		Autoinstall struct {
			UserData machine `yaml:"user-data"`
		} `yaml:"autoinstall"`
		machine `yaml:",inline"`
	}
	if err := yaml.Unmarshal(answers, &doc); err != nil {
		t.Fatalf("the answers are no YAML: %v\n%s", err, answers)
	}
	got := doc.machine
	if !cloud {
		got = doc.Autoinstall.UserData
	}
	if got.Hostname != "lab" || len(got.WriteFiles) != 1 {
		t.Fatalf("the answers name %q with %d files; want lab with the values:\n%s", got.Hostname,
			len(got.WriteFiles), answers)
	}
	return got.WriteFiles[0].Content
}

func TestServersAddWritesTheAnswersToTheVolume(t *testing.T) {
	p, m, fingerprint := serverAddFixture(t)
	status, stdout, stderr := runWs(p, "macos", "servers", "add", "lab", "--volume", "/Volumes/CIDATA")
	if status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	want := values.Text("WS_SECURITY_MAC_KEY_FINGERPRINT", fingerprint, "WS_SLOT", "1")
	if got := hostValuesOf(t, m.Files["/Volumes/CIDATA/user-data"], false); got != want {
		t.Errorf("the host's values = %q, want %q", got, want)
	}
	if meta, ok := m.Files["/Volumes/CIDATA/meta-data"]; !ok || len(meta) != 0 {
		t.Errorf("meta-data = %q, %v; want an empty file", meta, ok)
	}
	if got := string(m.Files["/etc/ws/servers/lab/values.yml"]); got != values.Text("WS_SLOT", "1") {
		t.Errorf("the Mac's file = %q, want WS_SLOT: 1", got)
	}
	if m.Root["/etc/ws/servers/lab/values.yml"].Mode != 0o644 {
		t.Errorf("the Mac's file is not root's at 0644: %v", m.Root["/etc/ws/servers/lab/values.yml"])
	}
	if !strings.Contains(stdout, "run ws macos servers enroll --server lab") {
		t.Errorf("stdout %q names no enroll", stdout)
	}
	if m.Calls[len(m.Calls)-1] != macBootstrapCall {
		t.Errorf("calls %q; want the bootstrap last", m.Calls)
	}
}

func TestServersAddTakesTheSmallestFreeSlot(t *testing.T) {
	p, m, _ := serverAddFixture(t)
	for name, s := range map[string]string{"box": "1", "db": "3"} {
		m.Files["/etc/ws/servers/"+name+"/values.yml"] = []byte(values.Text("WS_SLOT", s))
		m.Dirs["/etc/ws/servers/"+name] = 0o755
	}
	if status, _, stderr := runWs(p, "macos", "servers", "add", "lab", "--volume", "/Volumes/CIDATA"); status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	if got := string(m.Files["/etc/ws/servers/lab/values.yml"]); got != values.Text("WS_SLOT", "2") {
		t.Errorf("the Mac's file = %q, want slot 2", got)
	}
}

func TestServersAddRewriteKeepsTheSlot(t *testing.T) {
	p, m, fingerprint := serverAddFixture(t)
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "5", "WS_IKEWARD_DNS", "10.30.0.53",
		"WS_IKEWARD_DOMAINS", "corp.example", "WS_IKEWARD_FLOORS", "10.30.0.0/16"))
	m.Dirs["/etc/ws/servers/lab"] = 0o755
	status, _, stderr := runWs(p, "macos", "servers", "add", "lab", "--rewrite", "--volume", "/Volumes/CIDATA")
	if status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	want := values.Text("WS_SLOT", "5", "WS_IKEWARD_DNS", "10.30.0.53", "WS_IKEWARD_DOMAINS", "corp.example",
		"WS_IKEWARD_FLOORS", "10.30.0.0/16")
	if got := string(m.Files["/etc/ws/servers/lab/values.yml"]); got != want {
		t.Errorf("the Mac's file = %q, want %q", got, want)
	}
	if got := hostValuesOf(t, m.Files["/Volumes/CIDATA/user-data"], false); !strings.Contains(got, "WS_SLOT: 5\n") ||
		!strings.Contains(got, fingerprint) {
		t.Errorf("the host's values = %q; want slot 5 and the key", got)
	}
}

// A rewrite keeps the cable's keys for the LAN, and drops them for a cloud VM, which takes none.
// Then it names the service that keeps the cable's address, as remove does.
func TestServersAddRewriteKeepsTheCableOnTheLANAlone(t *testing.T) {
	cable := []string{"WS_CABLE_SERVICE", "USB LAN", "WS_CABLE_INTERFACE", "enp5s0"}
	byHand := "By hand: the cable's service USB LAN keeps 10.77.0.2"
	for _, c := range []struct {
		args   []string
		want   string
		byHand bool
	}{
		{[]string{"--volume", "/Volumes/CIDATA"}, values.Text(append([]string{"WS_SLOT", "5"}, cable...)...), false},
		{[]string{"--target", "cloud", "--address", "vm.example"},
			values.Text("WS_SLOT", "5", "WS_TARGET", "cloud", "WS_REMOTE", "vm.example", "WS_REMOTE_SSH_PORT", "22"), true},
	} {
		p, m, _ := serverAddFixture(t)
		m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text(append([]string{"WS_SLOT", "5"}, cable...)...))
		m.Dirs["/etc/ws/servers/lab"] = 0o755
		status, stdout, stderr := runWs(p, append([]string{"macos", "servers", "add", "lab", "--rewrite"}, c.args...)...)
		if got := string(m.Files["/etc/ws/servers/lab/values.yml"]); status != 0 || got != c.want {
			t.Errorf("add %q: status %d, stderr %q, the Mac's file = %q; want 0 and %q", c.args, status, stderr, got, c.want)
		}
		if got := strings.Contains(stderr, byHand); got != c.byHand || strings.Contains(stdout, "By hand") {
			t.Errorf("add %q: stderr %q, stdout %q; want %q on stderr: %t", c.args, stderr, stdout, byHand, c.byHand)
		}
	}
}

func TestServersAddCloudPrintsTheConfigAlone(t *testing.T) {
	p, m, fingerprint := serverAddFixture(t)
	status, stdout, stderr := runWs(p, "macos", "servers", "add", "lab", "--target", "cloud",
		"--address", "vm.example", "--pool-source", "/dev/sdb")
	if status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	if !strings.HasPrefix(stdout, "#cloud-config\n") {
		t.Fatalf("stdout %q is not the cloud-config alone", stdout)
	}
	want := values.Text("WS_SECURITY_MAC_KEY_FINGERPRINT", fingerprint, "WS_SLOT", "1", "WS_INCUS_POOL_SOURCE", "/dev/sdb")
	if got := hostValuesOf(t, []byte(stdout), true); got != want {
		t.Errorf("the host's values = %q, want %q", got, want)
	}
	wantMac := values.Text("WS_SLOT", "1", "WS_TARGET", "cloud", "WS_REMOTE", "vm.example", "WS_REMOTE_SSH_PORT", "22")
	if got := string(m.Files["/etc/ws/servers/lab/values.yml"]); got != wantMac {
		t.Errorf("the Mac's file = %q, want %q", got, wantMac)
	}
	if _, ok := m.Files["/Volumes/CIDATA/user-data"]; ok || slices.ContainsFunc(m.Calls, func(c string) bool {
		return strings.Contains(c, "diskutil")
	}) {
		t.Error("a cloud VM's add read or wrote a volume")
	}
	if !strings.Contains(stderr, "ws macos servers enroll --server lab") || m.Calls[len(m.Calls)-1] != macBootstrapCall {
		t.Errorf("stderr %q, calls %q; want enroll named and the bootstrap last", stderr, m.Calls)
	}
}

func TestServersAddKeepsThePasswordOutOfEveryWrite(t *testing.T) {
	p, m, _ := serverAddFixture(t)
	_, stdout, stderr := runWs(p, "macos", "servers", "add", "lab", "--volume", "/Volumes/CIDATA")
	seen := append([]string{stdout, stderr}, m.Calls...)
	seen = append(seen, m.Inputs...)
	for _, data := range m.Files {
		seen = append(seen, string(data))
	}
	for _, s := range seen {
		if strings.Contains(s, addPassword) {
			t.Errorf("the password is in %q", s)
		}
	}
	if !strings.Contains(string(m.Files["/Volumes/CIDATA/user-data"]), `password: "$6$`) {
		t.Error("the answers hold no hash of root's password")
	}
}
