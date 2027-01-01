package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// disksLines is the disks role's host file.
type disksLines struct {
	Bootstrap struct {
		Packages map[string]string
		Files    map[string]map[string]any
		Services map[string]any
	}
}

func readDisksLines(t *testing.T) disksLines {
	text, err := os.ReadFile(rolesDir + "/disks/mise.host.toml")
	if err != nil {
		t.Fatal(err)
	}
	var f disksLines
	if err := toml.Unmarshal(text, &f); err != nil {
		t.Fatalf("disks/mise.host.toml: %v", err)
	}
	return f
}

// smartd's config and its hook go in before the package, whose postinst starts smartd on them. No
// service of mise's holds smartd, which skips itself on a virtual machine.
func TestHostRunsSmartdOnWsFiles(t *testing.T) {
	t.Parallel()
	f := readDisksLines(t)
	if f.Bootstrap.Packages["apt:smartmontools"] != "latest" {
		t.Errorf("packages = %v, want smartmontools", f.Bootstrap.Packages)
	}
	for path, want := range map[string][2]string{
		"/etc/smartd.conf":                 {"files/smartd.conf", "0644"},
		"/usr/local/sbin/ws-smartd-notify": {"files/ws-smartd-notify", "0755"},
	} {
		file := f.Bootstrap.Files[path]
		if file["source"] != want[0] || file["mode"] != want[1] || file["phase"] != "pre-packages" ||
			file["owner"] != "root" || file["group"] != "root" || file["notify"] != nil {
			t.Errorf("%s = %v, want %s at %s, root's, before the package, restarting nothing", path, file, want[0], want[1])
		}
	}
	if len(f.Bootstrap.Services) != 0 {
		t.Errorf("services = %v, want none: smartd's unit skips on a virtual machine", f.Bootstrap.Services)
	}
}

// disks-pool sees what a scrub finds, and zfsutils-linux starts its scrub by cron without asking for
// the package.
func TestDisksInstallsCronForTheScrub(t *testing.T) {
	t.Parallel()
	f := readDisksLines(t)
	if f.Bootstrap.Packages["apt:cron"] != "latest" {
		t.Errorf("packages = %v, want cron, which starts the pool's scrub", f.Bootstrap.Packages)
	}
}

// smartd warns of each problem once, by the role's hook alone: <nomailer> sends no mail.
func TestSmartdWarnsByTheBot(t *testing.T) {
	t.Parallel()
	conf, err := os.ReadFile(rolesDir + "/disks/files/smartd.conf")
	if err != nil {
		t.Fatal(err)
	}
	var rules []string
	for line := range strings.Lines(string(conf)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			rules = append(rules, line)
		}
	}
	want := "DEVICESCAN -a -n standby,q -s S/../../7/02 -m <nomailer> -M once -M exec /usr/local/sbin/ws-smartd-notify"
	if len(rules) != 1 || rules[0] != want {
		t.Errorf("smartd.conf's rules = %q, want %q alone", rules, want)
	}
	if !strings.HasPrefix(string(conf), "# Written by github.com/zadykian/ws") {
		t.Errorf("smartd.conf starts %q, want ws's header", strings.SplitN(string(conf), "\n", 2)[0])
	}
	hook, err := os.ReadFile(rolesDir + "/disks/files/ws-smartd-notify")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(hook), `printf '%s\n' "$SMARTD_FULLMESSAGE" | /usr/local/bin/ws ubuntu host notify send`) {
		t.Errorf("ws-smartd-notify = %q, want smartd's message piped to the bot", hook)
	}
}
