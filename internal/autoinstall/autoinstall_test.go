package autoinstall

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/internal/loginkeys"
)

// served is a made-up install.sh of a release, and stubSum its SHA-256.
const served = ": the install.sh of a release\n"

var stubSum = func() string { s := sha256.Sum256([]byte(served)); return hex.EncodeToString(s[:]) }()

const tag = "v0.13.0-rc.1"

func answersOf(values string) Answers {
	return Answers{Hostname: "lab", PasswordHash: "$6$saltstring$made-up", Keys: oneKey, Values: values} //nolint:gosec // a made-up hash
}

const keyLine = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAABAgMEBQYHCAkKCwwNDg8QERITFBUWFxgZGhscHR4f ci"

// oneKey is a list that is not ws's own, as a job's.
var oneKey = loginkeys.List{{Name: "ci", Line: keyLine}}

// firstFile is a file that cloud-init's write_files makes.
type firstFile struct{ Path, Owner, Permissions, Content string }

// firstFiles are the files that a host with the values takes at its first boot.
func firstFiles(values string) []firstFile {
	return []firstFile{
		{"/root/.ssh/authorized_keys", "root:root", "0600", keyLine + "\n"},
		{"/etc/ws/values.yml", "root:root", "0600", values},
	}
}

const hostValues = "WS_SLOT: 2\n"

// machine is the keys that the installer's user-data and a cloud-config share.
type machine struct {
	Users       []any  `yaml:"users"`
	DisableRoot *bool  `yaml:"disable_root"`
	PublicKeys  *bool  `yaml:"allow_public_ssh_keys"`
	Hostname    string `yaml:"hostname"`
	SSHPwauth   *bool  `yaml:"ssh_pwauth"`
	Chpasswd    struct {
		Expire *bool `yaml:"expire"`
		Users  []struct {
			Name, Type, Password string
		} `yaml:"users"`
	} `yaml:"chpasswd"`
	WriteFiles []firstFile `yaml:"write_files"`
	Runcmd     [][]string  `yaml:"runcmd"`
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
	if m.PublicKeys == nil || *m.PublicKeys {
		t.Errorf("allow_public_ssh_keys %v; want false, so root takes no key of a cloud's metadata", m.PublicKeys)
	}
	if len(m.Chpasswd.Users) != 1 || m.Chpasswd.Users[0].Name != "root" ||
		m.Chpasswd.Users[0].Password != "$6$saltstring$made-up" || m.Chpasswd.Expire == nil || *m.Chpasswd.Expire {
		t.Errorf("chpasswd %+v; want root's hash, unexpired", m.Chpasswd)
	}
	if want := firstFiles(values); !slices.Equal(m.WriteFiles, want) {
		t.Errorf("write_files %+v; want root's keys and the values, %+v", m.WriteFiles, want)
	}
	n := len(m.Runcmd)
	if n < 2 || !slices.Equal(m.Runcmd[n-2], []string{"env", "HOME=/root", "ws", "update", "--version", tag}) ||
		!slices.Equal(m.Runcmd[n-1], []string{"env", "HOME=/root", "ws", "ubuntu", "host", "setup"}) {
		t.Errorf("runcmd %q; want ws update --version %s, then the host's setup, last", m.Runcmd, tag)
	}
}

// checkFetch checks a fetch of install.sh: the tag's download, its sum, and one run of it.
func checkFetch(t *testing.T, script string) {
	t.Helper()
	if !strings.Contains(script, "curl -fsSL --proto =https --tlsv1.2 ") ||
		!strings.Contains(script, "    https://github.com/zadykian/ws/releases/download/"+tag+"/install.sh\n") ||
		!strings.Contains(script, `echo "`+stubSum+`  $dir/install.sh" | sha256sum -c -`) ||
		!strings.Contains(script, "\nWS_VERSION="+tag+` sh "$dir/install.sh"`+"\n") {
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
	if len(a.LateCommands) != 2 {
		t.Fatalf("late-commands %q; want the firewall, then install.sh", a.LateCommands)
	}
	checkFirewall(t, a.LateCommands[0][6], false)
	checkFetch(t, a.LateCommands[1][6])
	if len(a.UserData.Runcmd) != 2 {
		t.Errorf("runcmd %q; want the update and the setup alone", a.UserData.Runcmd)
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
	if len(m.Runcmd) != 4 {
		t.Fatalf("runcmd %q; want the firewall and the fetch before the update", m.Runcmd)
	}
	checkFirewall(t, m.Runcmd[0][2], true)
	checkFetch(t, m.Runcmd[1][2])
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
	for _, a := range []Answers{
		{"", "h", oneKey, "v"}, {"n", "", oneKey, "v"}, {"n", "h", nil, "v"}, {"n", "h", oneKey, ""},
	} {
		if _, err := CloudConfig(Release{tag, stubSum}, a); err == nil {
			t.Errorf("CloudConfig took %+v", a)
		}
	}
}

func TestValuesStayOneScalar(t *testing.T) {
	t.Parallel()
	values := "WS_PUBLIC_ADDRESS: a:b # not a comment\n\"quoted\" \\ back\n\ttab\n- item\nkey: {x: y}\n"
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
		if !slices.Equal(got, firstFiles(values)) {
			t.Errorf("the files came back as %+v, want %+v", got, firstFiles(values))
		}
	}
}
