package secrets_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/effect/local"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// The known_hosts of the home /h, and ssh-keygen's search of it for the host of the server lab.
const (
	knownHosts = "/h/.ssh/known_hosts"
	findLine   = "ssh-keygen -F host.lab -f " + knownHosts
	scanLine   = "ssh-keyscan -t ed25519 -p 22022 192.0.2.7"
)

// newerKey is the key of hostKey's host after a rebuild, and otherHost a second host's.
const (
	newerKey  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHostC"
	otherHost = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHostB"
)

// knowing is a Mac whose known_hosts ssh-keygen -F answers with out.
func knowing(out string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files[knownHosts] = []byte("host.lab " + hostKey + "\n")
	m.Results[findLine] = effecttest.Result{Out: []byte(out)}
	return m
}

func TestHostKeyTakesTheEd25519Line(t *testing.T) {
	t.Parallel()
	m := knowing("# Host host.lab found: line 2 \n" +
		"host.lab ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTY=\n" +
		"# Host host.lab found: line 3 \n" +
		"|1|lPIqZ/QGD4Ys4dRxDJWPSzVxDEY=|JwPTCV5s9n6jwY9UJX6AyiOdcRA= " + hostKey + "\n" +
		"# Host host.lab found: line 4 REVOKED\n" +
		"@revoked host.lab " + otherHost + "\n")
	key, err := secrets.HostKey(context.Background(), m, "/h", "host.lab")
	if err != nil || key != hostKey {
		t.Errorf("HostKey gives %q, %v, want %s", key, err, hostKey)
	}
}

func TestHostKeyIsEmptyWithoutTheFileOrTheEntry(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	if key, err := secrets.HostKey(context.Background(), m, "/h", "host.lab"); err != nil || key != "" {
		t.Errorf("HostKey without known_hosts gives %q, %v, want nothing", key, err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run ") }) {
		t.Errorf("HostKey without known_hosts ran %q", m.Calls)
	}
	m = knowing("")
	m.Results[findLine] = effecttest.Result{Err: effecttest.ExitError(1)}
	if key, err := secrets.HostKey(context.Background(), m, "/h", "host.lab"); err != nil || key != "" {
		t.Errorf("HostKey without lab's entry gives %q, %v, want nothing", key, err)
	}
}

func TestHostKeyFailsWhereSshKeygenFails(t *testing.T) {
	t.Parallel()
	m := knowing("")
	m.Results[findLine] = effecttest.Result{Err: errors.New("exit status 255: Cannot stat")}
	if key, err := secrets.HostKey(context.Background(), m, "/h", "host.lab"); err == nil {
		t.Errorf("HostKey gives %q, want an error", key)
	}
}

func TestHostKeyRefusesTwoEd25519Keys(t *testing.T) {
	t.Parallel()
	m := knowing("host.lab " + hostKey + "\nhost.lab " + newerKey + "\n")
	_, err := secrets.HostKey(context.Background(), m, "/h", "host.lab")
	if err == nil || !strings.Contains(err.Error(), "two ed25519 keys") {
		t.Errorf("HostKey gives %v, want two keys refused", err)
	}
}

// known_hosts files a host's key under host.NAME alone: the server's name is its guest main's.
func TestKnownHostsRefuseAnyNameButTheHosts(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"lab", "-lab", "host.", "host.-lab", "main.lab", "host.lab.x"} {
		m := knowing("")
		_, err := secrets.HostKey(context.Background(), m, "/h", name)
		if err == nil || !strings.Contains(err.Error(), "is not a server's host: host.NAME") || len(m.Calls) > 0 {
			t.Errorf("HostKey of %s gives %v after %q, want a refusal before any call", name, err, m.Calls)
		}
		if err := secrets.RecordHostKey(m, "/h", name, hostKey); err == nil {
			t.Errorf("RecordHostKey of %s passes, want a refusal", name)
		}
	}
}

// The default guests' lines go by name, hashed or not, and another guest's where it stands in plain
// text. Another server's stay, one whose name ends the same way too.
func TestForgetDropsTheHostAndItsGuests(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[knownHosts] = []byte("host.srv ssh-ed25519 AAAA\nhost.lab ssh-ed25519 BBBB\nhost.a-lab ssh-ed25519 JJJJ\n" +
		"main.srv ssh-ed25519 CCCC\nmain.lab ssh-ed25519 DDDD\nbox.a-lab ssh-ed25519 KKKK\n" +
		"|1|c2FsdA==|aGFzaA== ssh-ed25519 EEEE\n[box.lab]:2222,10.0.0.9 ssh-ed25519 FFFF\n# old.lab ssh-ed25519 GGGG\n" +
		"@cert-authority *.lab ssh-ed25519 HHHH\nbox.lab.example ssh-ed25519 IIII\n")
	var want []string
	for _, known := range []string{"host.lab", "main.lab", "review.lab", "[box.lab]:2222"} {
		find, drop := "ssh-keygen -F "+known+" -f "+knownHosts, "ssh-keygen -R "+known+" -f "+knownHosts
		want = append(want, "run "+find)
		if known == "review.lab" {
			m.Results[find] = effecttest.Result{Err: effecttest.ExitError(1)}
			continue
		}
		m.Results[find] = effecttest.Result{Out: []byte("# Host " + known + " found: line 2\n")}
		m.Results[drop] = effecttest.Result{}
		want = append(want, "run "+drop)
	}
	if byHand, err := secrets.Forget(context.Background(), m, "/h", "lab"); err != nil || byHand != "" {
		t.Fatalf("Forget gives %q, %v, want every line dropped", byHand, err)
	}
	if dropped := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !strings.HasPrefix(c, "run ") }); !slices.Equal(dropped, want) {
		t.Errorf("Forget ran %q, want %q", dropped, want)
	}
}

// The real ssh-keygen drops a pattern that matches the host and keeps a marked line. It drops nothing
// from a file with a line that it cannot parse, which stops no server that the file does not hold.
func TestForgetByTheRealSshKeygen(t *testing.T) {
	t.Parallel()
	const (
		key     = " ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMQ7rY8i7iZ4VfkUpKcGgJ4ZLrE3h8b1rHq1ySTsGTB9\n"
		invalid = "old.example ssh-dss AAAA\n"
		kept    = "host.srv" + key + "@cert-authority *.lab" + key
	)
	for _, c := range []struct{ name, text, want, err string }{
		{"lab's lines", kept + "host.lab" + key + "main.lab" + key, kept, ""},
		{"a pattern", "host.l*" + key + kept, kept, ""},
		{"an invalid line and no line of lab", invalid + "host.srv" + key, invalid + "host.srv" + key, ""},
		{"an invalid line and lab's", invalid + "host.lab" + key, invalid + "host.lab" + key, "where ssh-keygen names an invalid line, delete it"},
	} {
		home := t.TempDir()
		file := secrets.KnownHosts(home)
		if err := os.Mkdir(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := secrets.Forget(t.Context(), local.OSMachine{}, home, "lab")
		if (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: Forget gives %v, want %q", c.name, err, c.err)
		}
		if got, err := os.ReadFile(file); err != nil || string(got) != c.want { //nolint:gosec // a file of the test's own
			t.Errorf("%s: known_hosts holds %q, %v, want %q", c.name, got, err, c.want)
		}
	}
}

func TestRecordHostKeyAppendsALine(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs["/h"] = 0o755
	if err := secrets.RecordHostKey(m, "/h", "host.lab", hostKey); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files[knownHosts]); got != "host.lab "+hostKey+"\n" || m.Modes[knownHosts] != 0o600 ||
		m.Dirs["/h/.ssh"] != 0o700 {
		t.Errorf("known_hosts is %q, %o in .ssh %o, want lab's line, 600 in 700", got, m.Modes[knownHosts], m.Dirs["/h/.ssh"])
	}
	m.Files[knownHosts] = []byte("box " + otherHost)
	m.Modes[knownHosts] = 0o644
	if err := secrets.RecordHostKey(m, "/h", "host.lab", hostKey); err != nil {
		t.Fatal(err)
	}
	want := "box " + otherHost + "\nhost.lab " + hostKey + "\n"
	if got := string(m.Files[knownHosts]); got != want || m.Modes[knownHosts] != 0o600 {
		t.Errorf("known_hosts is %q, %o, want %q, 600", got, m.Modes[knownHosts], want)
	}
	// Through a pending file, as ws's own user's: a failed write keeps every host's key.
	if got := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !written(c) }); !slices.Equal(got,
		[]string{"atomic " + knownHosts + " 600", "atomic " + knownHosts + " 600"}) || m.Owners[knownHosts] != [2]int{-1, -1} {
		t.Errorf("RecordHostKey wrote known_hosts in place, or as another's: %q, owner %v", got, m.Owners[knownHosts])
	}
}

func TestRecordHostKeyRefusesALink(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/h/dotfiles/known_hosts"] = []byte("box " + otherHost + "\n")
	m.Links[knownHosts] = "/h/dotfiles/known_hosts"
	err := secrets.RecordHostKey(m, "/h", "host.lab", hostKey)
	if err == nil || !strings.Contains(err.Error(), "by hand") {
		t.Errorf("RecordHostKey gives %v, want the link left by hand", err)
	}
	if slices.ContainsFunc(m.Calls, written) {
		t.Errorf("RecordHostKey wrote through a link: %q", m.Calls)
	}
}

func TestRecordHostKeyRefusesAKeyOfAnotherForm(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	for _, key := range []string{"ssh-rsa AAAAB3", hostKey + "\nhost.lab " + otherHost, ""} {
		if err := secrets.RecordHostKey(m, "/h", "host.lab", key); err == nil {
			t.Errorf("RecordHostKey of %q passes, want a refusal", key)
		}
	}
	if len(m.Calls) > 0 {
		t.Errorf("RecordHostKey of a bad key made calls: %q", m.Calls)
	}
}

func TestScanHostKeyTakesTheEd25519Line(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[scanLine] = effecttest.Result{Out: []byte("[192.0.2.7]:22022 " + hostKey + "\n")}
	key, err := secrets.ScanHostKey(context.Background(), m, "192.0.2.7", 22022)
	if err != nil || key != hostKey {
		t.Errorf("ScanHostKey gives %q, %v, want %s", key, err, hostKey)
	}
}

func TestScanHostKeyWithNoKeyFails(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[scanLine] = effecttest.Result{}
	if key, err := secrets.ScanHostKey(context.Background(), m, "192.0.2.7", 22022); err == nil {
		t.Errorf("ScanHostKey of no key gives %q, want an error", key)
	}
	m.Results[scanLine] = effecttest.Result{Err: effecttest.ExitError(1)}
	if key, err := secrets.ScanHostKey(context.Background(), m, "192.0.2.7", 22022); err == nil {
		t.Errorf("ScanHostKey of a failed scan gives %q, want an error", key)
	}
}

func TestScanHostKeyRefusesABadTarget(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	for _, tc := range []struct {
		host string
		port int
	}{{"-oProxyCommand=x", 22}, {"", 22}, {"192.0.2.7", 0}, {"192.0.2.7", 65536}} {
		if _, err := secrets.ScanHostKey(context.Background(), m, tc.host, tc.port); err == nil {
			t.Errorf("ScanHostKey of %q, %d passes, want a refusal", tc.host, tc.port)
		}
	}
	if len(m.Calls) > 0 {
		t.Errorf("ScanHostKey of a bad target ran %q", m.Calls)
	}
}

func TestFingerprintGivesTheKeyOnStdin(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	const line = "256 SHA256:VGc8S0NoA9ZOJ4miob/XKIfRhlAe01DG9Zhy61iO4Qc no comment (ED25519)"
	m.Results["ssh-keygen -l -f -"] = effecttest.Result{Out: []byte(line + "\n")}
	got, err := secrets.Fingerprint(context.Background(), m, hostKey)
	if err != nil || got != line {
		t.Errorf("Fingerprint gives %q, %v, want %s", got, err, line)
	}
	if !slices.Equal(m.Inputs, []string{hostKey + "\n"}) || slices.ContainsFunc(m.Calls,
		func(c string) bool { return strings.Contains(c, "AAAA") }) {
		t.Errorf("Fingerprint's input is %q and its calls %q, want the key on stdin alone", m.Inputs, m.Calls)
	}
}
