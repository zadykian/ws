package cli

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	"golang.org/x/crypto/bcrypt"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/macos/values"
)

// addSum is a made-up SHA-256 of install.sh, as a release's build stamps one.
const addSum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// addPassword is the made-up console password that each test types twice.
const addPassword = "made-up console password"

const macBootstrapCall = "run /usr/local/bin/mise -C /opt/ws/macos bootstrap --yes"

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

// serverAddFixture is a Mac with srv at slot 0, a CIDATA stick and a release's ws, at whose console
// the password is typed twice. It holds a WS_KEYS of its own, which reaches no
// host.
func serverAddFixture(t *testing.T) (enginecli.Env, *effecttest.Machine) {
	t.Helper()
	m := effecttest.NewMachine()
	oneServer(m)
	m.Results["diskutil info -plist /Volumes/CIDATA"] = effecttest.Result{Out: plist("msdos", "CIDATA")}
	m.Results[strings.TrimPrefix(macBootstrapCall, "run ")] = effecttest.Result{}
	p := withEnv(fakeProcess(), map[string]string{"HOME": "/h", "WS_KEYS": "[{name: mac, key: made-up}]"})
	p.Machine = m
	p.Version, p.InstallSum = "v0.13.0", addSum
	p.Console = &clitest.Console{Terminal: true, Passwords: [][]byte{[]byte(addPassword), []byte(addPassword)}}
	return p, m
}

// labAlone makes lab the Mac's one server, with text as its file.
func labAlone(text string) func(*effecttest.Machine) {
	return func(m *effecttest.Machine) {
		delete(m.Files, "/etc/ws/servers/srv/values.yml")
		delete(m.Dirs, "/etc/ws/servers/srv")
		m.Files["/etc/ws/servers/lab/values.yml"] = []byte(text)
		m.Dirs["/etc/ws/servers/lab"] = 0o755
	}
}

// hostValuesOf returns the values that the answers write to the host's /etc/ws/values.yml. It fails
// where the answers give root another list of keys than ws's own.
func hostValuesOf(t *testing.T, answers []byte, cloud bool) string {
	t.Helper()
	type machine struct {
		WriteFiles []struct{ Path, Content string } `yaml:"write_files"`
		Hostname   string                           `yaml:"hostname"`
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
	files := map[string]string{}
	for _, f := range got.WriteFiles {
		files[f.Path] = f.Content
	}
	if got.Hostname != "lab" || len(files) != 2 {
		t.Fatalf("the answers name %q with %d files; want lab with root's keys and the values:\n%s",
			got.Hostname, len(files), answers)
	}
	if keys, want := files["/root/.ssh/authorized_keys"], loginkeys.Default().AuthorizedKeys(); keys != want {
		t.Errorf("root's keys = %q, want ws's own, %q", keys, want)
	}
	return files["/etc/ws/values.yml"]
}

func TestServersAddWritesTheAnswersToTheVolume(t *testing.T) {
	t.Parallel()
	p, m := serverAddFixture(t)
	status, stdout, stderr := runWs(p, "macos", "servers", "add", "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	if status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	want := values.Text("WS_SLOT", "1")
	if got := hostValuesOf(t, m.Files["/Volumes/CIDATA/user-data"], false); got != want {
		t.Errorf("the host's values = %q, want %q", got, want)
	}
	if meta, ok := m.Files["/Volumes/CIDATA/meta-data"]; !ok || len(meta) != 0 {
		t.Errorf("meta-data = %q, %v; want an empty file", meta, ok)
	}
	want = values.Text("WS_SLOT", "1", "WS_PUBLIC_ADDRESS", "203.0.113.7", "WS_PUBLIC_SSH_PORT", "22022")
	if got := string(m.Files["/etc/ws/servers/lab/values.yml"]); got != want {
		t.Errorf("the Mac's file = %q, want %q", got, want)
	}
	if m.Root["/etc/ws/servers/lab/values.yml"].Mode != 0o644 {
		t.Errorf("the Mac's file is not root's at 0644: %v", m.Root["/etc/ws/servers/lab/values.yml"])
	}
	if !strings.Contains(stdout, "forward the router's TCP port 22022 to the host's 22, then run ws macos servers "+
		"enroll --server lab") {
		t.Errorf("stdout %q names no forward and enroll", stdout)
	}
	if m.Calls[len(m.Calls)-1] != macBootstrapCall {
		t.Errorf("calls %q; want the bootstrap last", m.Calls)
	}
}

func TestServersAddTakesTheSmallestFreeSlot(t *testing.T) {
	t.Parallel()
	p, m := serverAddFixture(t)
	for name, s := range map[string]string{"hub": "1", "db": "3"} {
		m.Files["/etc/ws/servers/"+name+"/values.yml"] = []byte(slotted(s))
		m.Dirs["/etc/ws/servers/"+name] = 0o755
	}
	if status, _, stderr := runWs(p, "macos", "servers", "add", "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022"); status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	if got := string(m.Files["/etc/ws/servers/lab/values.yml"]); got != values.Text("WS_SLOT", "2",
		"WS_PUBLIC_ADDRESS", "203.0.113.7", "WS_PUBLIC_SSH_PORT", "22022") {
		t.Errorf("the Mac's file = %q, want slot 2", got)
	}
}

func TestServersAddRewriteKeepsTheSlot(t *testing.T) {
	t.Parallel()
	p, m := serverAddFixture(t)
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(slotted("5"))
	m.Dirs["/etc/ws/servers/lab"] = 0o755
	status, _, stderr := runWs(p, "macos", "servers", "add", "lab", "--rewrite", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	if status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	want := values.Text("WS_SLOT", "5", "WS_PUBLIC_ADDRESS", "203.0.113.7", "WS_PUBLIC_SSH_PORT", "22022")
	if got := string(m.Files["/etc/ws/servers/lab/values.yml"]); got != want {
		t.Errorf("the Mac's file = %q, want %q", got, want)
	}
	if got := hostValuesOf(t, m.Files["/Volumes/CIDATA/user-data"], false); got != values.Text("WS_SLOT", "5") {
		t.Errorf("the host's values = %q; want slot 5", got)
	}
}

// lab stands alone, so that slot 0 is free for a file that sets none.
func TestServersAddRewriteMendsAFileWhoseSlotReads(t *testing.T) {
	t.Parallel()
	for text, slot := range map[string]string{
		"WS_PUBLIC_ADDRESS: 203.0.113.9\nWS_PUBLIC_SSH_PORT: 22\n": "0",
		"WS_SLOT:\n":                           "0",
		"WS_SLOT: 5\nWS_PUBLIC_ADDRESS: a_b\n": "5",
		"WS_SLOT: 5\nWS_PUBLIC_SSH_PORT: x\n":  "5",
	} {
		p, m := serverAddFixture(t)
		labAlone(text)(m)
		status, _, stderr := runWs(p, "macos", "servers", "add", "lab", "--rewrite", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
		if status != 0 {
			t.Errorf("%q: status %d, stderr %q", text, status, stderr)
			continue
		}
		want := values.Text("WS_SLOT", slot, "WS_PUBLIC_ADDRESS", "203.0.113.7", "WS_PUBLIC_SSH_PORT", "22022")
		if got := string(m.Files["/etc/ws/servers/lab/values.yml"]); got != want {
			t.Errorf("%q: the Mac's file = %q, want %q", text, got, want)
		}
		if got := hostValuesOf(t, m.Files["/Volumes/CIDATA/user-data"], false); got != values.Text("WS_SLOT", slot) {
			t.Errorf("%q: the host's values = %q; want slot %s", text, got, slot)
		}
	}
}

func TestServersAddCloudPrintsTheConfigAlone(t *testing.T) {
	t.Parallel()
	p, m := serverAddFixture(t)
	status, stdout, stderr := runWs(p, "macos", "servers", "add", "lab", "--target", "cloud",
		"--address", "vm.example", "--port", "22", "--pool-source", "/dev/sdb")
	if status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	if !strings.HasPrefix(stdout, "#cloud-config\n") {
		t.Fatalf("stdout %q is not the cloud-config alone", stdout)
	}
	want := values.Text("WS_SLOT", "1", "WS_INCUS_POOL_SOURCE", "/dev/sdb")
	if got := hostValuesOf(t, []byte(stdout), true); got != want {
		t.Errorf("the host's values = %q, want %q", got, want)
	}
	wantMac := values.Text("WS_SLOT", "1", "WS_PUBLIC_ADDRESS", "vm.example", "WS_PUBLIC_SSH_PORT", "22")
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

// A second add refuses the name that the Mac then holds, so the error names ws macos setup.
func TestServersAddNamesSetupWhereTheMacsBootstrapFails(t *testing.T) {
	t.Parallel()
	for target, flags := range map[string][]string{
		"metal": {"--volume", "/Volumes/CIDATA"},
		"cloud": nil,
	} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			p, m := serverAddFixture(t)
			m.Results[strings.TrimPrefix(macBootstrapCall, "run ")] = effecttest.Result{Err: effecttest.ExitError(1)}
			args := []string{"macos", "servers", "add", "lab", "--target", target, "--address", "203.0.113.7", "--port", "22022"}
			status, _, stderr := runWs(p, append(args, flags...)...)
			want := "mise -C /opt/ws/macos bootstrap: exit status 1: run ws macos setup, which writes ssh's config for lab\n"
			if status != 1 || !strings.HasSuffix(stderr, want) {
				t.Errorf("status = %d, stderr = %q; want 1 and %q last", status, stderr, want)
			}
		})
	}
}

func TestServersAddKeepsThePasswordOutOfEveryWrite(t *testing.T) {
	t.Parallel()
	p, m := serverAddFixture(t)
	_, stdout, stderr := runWs(p, "macos", "servers", "add", "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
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
	_, rest, _ := strings.Cut(string(m.Files["/Volumes/CIDATA/user-data"]), `password: "`)
	hash, _, _ := strings.Cut(rest, `"`)
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(addPassword)); err != nil || !strings.HasPrefix(hash, "$2a$12$") {
		t.Errorf("root's hash in the answers = %q: %v; want one of the password typed, at cost 12", hash, err)
	}
}
