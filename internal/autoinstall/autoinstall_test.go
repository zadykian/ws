package autoinstall

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// served is the install.sh that the install job's stub curl serves, and stubSum its SHA-256.
const served = ": the install.sh of a release\n"

var stubSum = func() string { s := sha256.Sum256([]byte(served)); return hex.EncodeToString(s[:]) }()

const tag = "v0.13.0-rc.1"

// fingerprint is a made-up key's, of the form ssh-keygen -l prints.
const fingerprint = "SHA256:" + "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ"

func answersOf(values string) Answers {
	return Answers{Hostname: "lab", PasswordHash: "$6$saltstring$made-up", Values: values} //nolint:gosec // a made-up hash
}

var hostValues = "WS_SECURITY_MAC_KEY_FINGERPRINT: \"" + fingerprint + "\"\nWS_SLOT: 2\n"

// machine is the keys that the installer's user-data and a cloud-config share.
type machine struct {
	Users       []any  `yaml:"users"`
	DisableRoot *bool  `yaml:"disable_root"`
	Hostname    string `yaml:"hostname"`
	SSHPwauth   *bool  `yaml:"ssh_pwauth"`
	Chpasswd    struct {
		Expire *bool `yaml:"expire"`
		Users  []struct {
			Name, Type, Password string
		} `yaml:"users"`
	} `yaml:"chpasswd"`
	WriteFiles []struct {
		Path, Owner, Permissions, Content string
	} `yaml:"write_files"`
	Runcmd [][]string `yaml:"runcmd"`
}

func parseYAML(t *testing.T, text []byte, into any) {
	t.Helper()
	if !strings.HasPrefix(string(text), "#cloud-config\n") {
		t.Fatalf("the answers do not open with #cloud-config:\n%s", text)
	}
	if err := yaml.Unmarshal(text, into); err != nil {
		t.Fatalf("the answers are no YAML: %v\n%s", err, text)
	}
}

// checkMachine checks the keys the host takes at its first boot, whichever file holds them.
func checkMachine(t *testing.T, m machine, values string) {
	t.Helper()
	if m.Hostname != "lab" || len(m.Users) != 0 || m.DisableRoot == nil || *m.DisableRoot {
		t.Errorf("hostname %q, users %v, disable_root %v; want lab, none, false", m.Hostname, m.Users, m.DisableRoot)
	}
	if len(m.Chpasswd.Users) != 1 || m.Chpasswd.Users[0].Name != "root" ||
		m.Chpasswd.Users[0].Password != "$6$saltstring$made-up" || m.Chpasswd.Expire == nil || *m.Chpasswd.Expire {
		t.Errorf("chpasswd %+v; want root's hash, unexpired", m.Chpasswd)
	}
	if len(m.WriteFiles) != 1 || m.WriteFiles[0].Path != "/etc/ws/values.yml" ||
		m.WriteFiles[0].Permissions != "0600" || m.WriteFiles[0].Content != values {
		t.Errorf("write_files %+v; want the values at 0600", m.WriteFiles)
	}
	n := len(m.Runcmd)
	if n < 3 || !slices.Equal(m.Runcmd[n-2], []string{"env", "HOME=/root", "ws", "update", "--version", tag}) ||
		!slices.Equal(m.Runcmd[n-1], []string{"env", "HOME=/root", "ws", "ubuntu", "host", "setup"}) {
		t.Errorf("runcmd %q; want ws update --version %s, then the host's setup, last", m.Runcmd, tag)
	}
	if !strings.Contains(m.Runcmd[n-3][2], "WS_SECURITY_MAC_KEY_FINGERPRINT") {
		t.Errorf("runcmd %q keeps no Mac key before the update", m.Runcmd)
	}
}

// checkFetch checks a fetch of install.sh: the tag's download, its sum, and one run of it.
func checkFetch(t *testing.T, script string) {
	t.Helper()
	if !strings.Contains(script, "releases/download/"+tag+"/install.sh") ||
		!strings.Contains(script, `echo "`+stubSum+`  $dir/install.sh" | sha256sum -c -`) ||
		strings.Count(script, "WS_VERSION="+tag+" ") != 1 {
		t.Errorf("the fetch of install.sh is not the release's:\n%s", script)
	}
}

// checkFirewall checks the firewall's commands in order: incoming denied, SSH's rule as mise
// renders the security role's rule ssh, then ufw on at boot. ufw stays off while it takes the
// rules, and only a cloud VM, whose ufw already started, loads them by a restart.
func checkFirewall(t *testing.T, script string, cloud bool) {
	t.Helper()
	want := []string{
		"ufw default deny incoming",
		"ufw allow proto tcp from any to any port 22 comment 'mise:ssh'",
		"sed -i 's/^ENABLED=.*/ENABLED=yes/' /etc/ufw/ufw.conf",
		"grep -qx ENABLED=yes /etc/ufw/ufw.conf",
	}
	if cloud {
		want = append(want, "systemctl restart ufw")
	}
	if got := strings.Split(strings.TrimRight(script, "\n"), "\n"); !slices.Equal(got, want) {
		t.Errorf("the firewall's commands are\n%s\nwant\n%s", script, strings.Join(want, "\n"))
	}
}

func TestUserDataFillsTheAnswers(t *testing.T) {
	t.Parallel()
	text, err := UserData(Release{tag, stubSum}, answersOf(hostValues))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Autoinstall struct {
			InteractiveSections []string   `yaml:"interactive-sections"`
			EarlyCommands       []string   `yaml:"early-commands"`
			Packages            []string   `yaml:"packages"`
			LateCommands        [][]string `yaml:"late-commands"`
			UserData            machine    `yaml:"user-data"`
		} `yaml:"autoinstall"`
	}
	parseYAML(t, text, &doc)
	a := doc.Autoinstall
	checkMachine(t, a.UserData, hostValues)
	if a.UserData.SSHPwauth != nil {
		t.Error("the installer's user-data sets ssh_pwauth, which the installer's ssh section owns")
	}
	if len(a.LateCommands) != 3 || !strings.Contains(a.LateCommands[1][6], "ssh-import-id gh:zadykian") {
		t.Fatalf("late-commands %q; want the firewall, the import of root's keys, then install.sh", a.LateCommands)
	}
	checkFirewall(t, a.LateCommands[0][6], false)
	checkFetch(t, a.LateCommands[2][6])
	if len(a.UserData.Runcmd) != 3 {
		t.Errorf("runcmd %q; want the keep line, the update and the setup alone", a.UserData.Runcmd)
	}
	// The first boot's own commands leave ufw to the late commands and the security role.
	for _, argv := range a.UserData.Runcmd {
		if strings.Contains(strings.Join(argv, " "), "ufw") {
			t.Errorf("the installer's first boot runs %q; want ufw set by the late commands alone", argv)
		}
	}
	if !slices.Contains(a.Packages, "avahi-daemon") || !slices.Contains(a.Packages, "ufw") ||
		!slices.Equal(a.InteractiveSections, []string{"storage", "network"}) {
		t.Errorf("packages %q, interactive-sections %q", a.Packages, a.InteractiveSections)
	}
	// A failing early command stops the install, so the Wi-Fi's package may fail alone.
	if !slices.Equal(a.EarlyCommands, []string{"apt-get install -y wpasupplicant || true"}) {
		t.Errorf("early-commands %q; want wpasupplicant's install, which may fail", a.EarlyCommands)
	}
	// A network key would be the screen's default, and its wifis would carry a password.
	var keys struct {
		Autoinstall map[string]any `yaml:"autoinstall"`
	}
	parseYAML(t, text, &keys)
	if _, ok := keys.Autoinstall["network"]; ok {
		t.Error("the answers hold a network key")
	}
}

func TestCloudConfigTakesTheAnswersAtTheTop(t *testing.T) {
	t.Parallel()
	text, err := CloudConfig(Release{tag, stubSum}, answersOf(hostValues))
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]any
	parseYAML(t, text, &top)
	if _, ok := top["autoinstall"]; ok {
		t.Error("the cloud-config holds the installer's key")
	}
	var m machine
	parseYAML(t, text, &m)
	checkMachine(t, m, hostValues)
	if m.SSHPwauth == nil || *m.SSHPwauth {
		t.Errorf("ssh_pwauth %v; want false", m.SSHPwauth)
	}
	if len(m.Runcmd) != 6 || !strings.Contains(m.Runcmd[1][2], "ssh-import-id gh:zadykian") {
		t.Fatalf("runcmd %q; want the firewall, the import and the fetch before the keep line", m.Runcmd)
	}
	checkFirewall(t, m.Runcmd[0][2], true)
	checkFetch(t, m.Runcmd[2][2])
}

func TestReleaseOfRefusesABuildOfNoRelease(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ version, sum string }{
		{"devel", stubSum},
		{"v0.13.1-0.20261212000000-abcdef012345", stubSum},
		{"v0.13.0+dirty", stubSum},
		{"v0.13.0", ""},
		{"v0.13.0", stubSum[1:]},
		{"v0.13.0", strings.ToUpper(stubSum)},
	} {
		_, err := ReleaseOf(c.version, c.sum)
		if err == nil || !strings.Contains(err.Error(), "this ws is "+c.version+", no release's build") {
			t.Errorf("ReleaseOf(%q, %q) = %v; want the refusal", c.version, c.sum, err)
		}
		if _, err := UserData(Release{c.version, c.sum}, answersOf(hostValues)); err == nil {
			t.Errorf("UserData took the build %q, %q", c.version, c.sum)
		}
	}
	if r, err := ReleaseOf(tag, stubSum); err != nil || r != (Release{tag, stubSum}) {
		t.Errorf("ReleaseOf(%s) = %v, %v", tag, r, err)
	}
}

func TestAnswersRefuseAnEmptyField(t *testing.T) {
	t.Parallel()
	for _, a := range []Answers{{"", "h", "v"}, {"n", "", "v"}, {"n", "h", ""}} {
		if _, err := CloudConfig(Release{tag, stubSum}, a); err == nil {
			t.Errorf("CloudConfig took %+v", a)
		}
	}
}

func TestValuesStayOneScalar(t *testing.T) {
	t.Parallel()
	values := "WS_REMOTE: a:b # not a comment\n\"quoted\" \\ back\n\ttab\n- item\nkey: {x: y}\n"
	for _, write := range []func(Release, Answers) ([]byte, error){UserData, CloudConfig} {
		text, err := write(Release{tag, stubSum}, answersOf(values))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Autoinstall struct {
				UserData machine `yaml:"user-data"`
			} `yaml:"autoinstall"`
			machine `yaml:",inline"`
		}
		parseYAML(t, text, &doc)
		got := doc.WriteFiles
		if doc.Autoinstall.UserData.WriteFiles != nil {
			got = doc.Autoinstall.UserData.WriteFiles
		}
		if len(got) != 1 || got[0].Content != values {
			t.Errorf("values came back as %+v, want %q", got, values)
		}
	}
}

// TestWriteAnswers writes the answers that the install job checks (.github/autoinstall-checks.sh),
// where WS_ANSWERS_DIR names a directory. They are user-data, an empty meta-data and cloud-config,
// beside install.sh, which the script's stub curl serves.
func TestWriteAnswers(t *testing.T) {
	t.Parallel()
	dir := os.Getenv("WS_ANSWERS_DIR")
	if dir == "" {
		t.Skip("WS_ANSWERS_DIR names no directory")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // CI names its own directory
		t.Fatal(err)
	}
	user, err := UserData(Release{tag, stubSum}, answersOf(hostValues))
	if err != nil {
		t.Fatal(err)
	}
	cloud, err := CloudConfig(Release{tag, stubSum}, answersOf(hostValues))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"user-data": user, "meta-data": nil, "cloud-config": cloud, "install.sh": []byte(served),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil { //nolint:gosec // as above
			t.Fatal(err)
		}
	}
}
