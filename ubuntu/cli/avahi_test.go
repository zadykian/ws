package cli

import (
	"bufio"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/ubuntu/roles/incus"
)

const (
	avahiFile = rolesDir + "/base/mise.host.toml"
	avahiConf = rolesDir + "/base/files/avahi-daemon.conf"
)

// avahiLines is the part of base's host file that sets up avahi.
type avahiLines struct {
	Bootstrap struct {
		Packages    map[string]string
		Directories map[string]map[string]any
		Files       map[string]map[string]any
		Services    map[string]map[string]any
	}
}

func readAvahiLines(t *testing.T) avahiLines {
	text, err := os.ReadFile(avahiFile)
	if err != nil {
		t.Fatal(err)
	}
	var f avahiLines
	if err := toml.Unmarshal(text, &f); err != nil {
		t.Fatalf("%s: %v", avahiFile, err)
	}
	return f
}

// avahiKeys reads the file's keys as section.key. A comment and a blank line carry none.
func avahiKeys(t *testing.T) map[string]string {
	f, err := os.Open(avahiConf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	keys, section := map[string]string{}, ""
	for sc := bufio.NewScanner(f); sc.Scan(); {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			section = strings.Trim(line, "[]")
		default:
			k, v, _ := strings.Cut(line, "=")
			keys[section+"."+k] = v
		}
	}
	return keys
}

// A host installs avahi, and its file and directory go in before the package, so that the postinst
// starts avahi on ws's file. A change to the file restarts the service.
func TestHostRunsAvahiOnItsFile(t *testing.T) {
	t.Parallel()
	f := readAvahiLines(t)
	if f.Bootstrap.Packages["apt:avahi-daemon"] != "latest" {
		t.Errorf("the host's packages hold no avahi-daemon: %v", f.Bootstrap.Packages)
	}
	if dir := f.Bootstrap.Directories["/etc/avahi"]; dir["phase"] != "pre-packages" {
		t.Errorf("/etc/avahi = %v, want it in before the package", dir)
	}
	file := f.Bootstrap.Files["/etc/avahi/avahi-daemon.conf"]
	notify, _ := file["notify"].([]any)
	if file["phase"] != "pre-packages" || file["source"] != "files/avahi-daemon.conf" ||
		file["mode"] != "0644" || file["owner"] != "root" || !reflect.DeepEqual(notify, []any{"avahi-daemon"}) {
		t.Errorf("avahi-daemon.conf = %v, want ws's file, before the package, notifying avahi-daemon", file)
	}
	svc := f.Bootstrap.Services["avahi-daemon"]
	if svc["state"] != "running" || svc["enabled"] != true || svc["on_change"] != "restart" {
		t.Errorf("avahi-daemon = %v, want running, enabled, restarted on a change", svc)
	}
}

// A guest holds no avahi: it hears no name, and its host's bridge denies it.
func TestGuestHoldsNoAvahi(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(rolesDir + "/*/mise.guest.toml")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		text, err := os.ReadFile(f) //nolint:gosec // a file of the tree, found by the test
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(text), "avahi") {
			t.Errorf("%s names avahi", f)
		}
	}
}

// avahi announces the hostname's addresses and nothing else: no service, no HINFO, no workstation
// record, no domain, no reflection and no wide-area lookup.
func TestAvahiAnnouncesTheAddressesAlone(t *testing.T) {
	t.Parallel()
	keys := avahiKeys(t)
	want := map[string]string{
		"publish.publish-addresses":               "yes",
		"publish.publish-hinfo":                   "no",
		"publish.publish-workstation":             "no",
		"publish.publish-domain":                  "no",
		"publish.disable-publishing":              "no",
		"publish.disable-user-service-publishing": "yes",
		"reflector.enable-reflector":              "no",
		"wide-area.enable-wide-area":              "no",
		"server.allow-point-to-point":             "no",
	}
	for k, v := range want {
		if keys[k] != v {
			t.Errorf("%s = %q, want %q", k, keys[k], v)
		}
	}
	text, err := os.ReadFile(avahiConf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(text), "# Written by github.com/zadykian/ws") {
		t.Error("avahi-daemon.conf lacks ws's header")
	}
}

// The guests' bridge is the one interface that avahi denies, so a guest never learns the name. A
// renamed bridge fails here.
func TestAvahiDeniesTheGuestsBridge(t *testing.T) {
	t.Parallel()
	if got := avahiKeys(t)["server.deny-interfaces"]; got != incus.BridgeName {
		t.Errorf("deny-interfaces = %q, want %q", got, incus.BridgeName)
	}
}

// ufw's stock before.rules and before6.rules pass UDP 5353 to mDNS's groups, so ws adds no rule and
// edits neither file. No file of a role names them, or a rule on that port.
func TestNoRoleTouchesUfwsMDNSRules(t *testing.T) {
	t.Parallel()
	words := []string{"before.rules", "before6.rules", "5353"}
	err := filepath.WalkDir(rolesDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name := d.Name()
		source := strings.HasSuffix(name, ".toml") || strings.HasSuffix(name, ".tmpl") ||
			(strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go"))
		if !source {
			return nil
		}
		text, err := os.ReadFile(path) //nolint:gosec // a file of the tree, found by the walk
		if err != nil {
			return err
		}
		for _, w := range words {
			if strings.Contains(string(text), w) {
				t.Errorf("%s names %q: ws leaves ufw's mDNS rules as they are", path, w)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
