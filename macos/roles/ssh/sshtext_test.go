package ssh_test

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/roles/ssh"
)

// textMachine answers the checks of Text for the server srv, with ssh happy: it reads its host,
// host.srv, the name srv and a guest of srv.
func textMachine() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["mktemp -d"] = effecttest.Result{Out: []byte("/tmp/x\n")}
	m.Results["rm -rf /tmp/x"] = effecttest.Result{}
	for _, file := range []string{"new", "whole"} {
		m.Results["ssh -T -G -F /tmp/x/"+file+" host.srv"] = effecttest.Result{}
		m.Results["ssh -T -G -F /tmp/x/"+file+" srv"] = effecttest.Result{Out: []byte(mainRead)}
		m.Results["ssh -T -G -F /tmp/x/"+file+" probe.srv"] = effecttest.Result{Out: []byte(guestRead)}
	}
	return m
}

// guestRead is what ssh -G prints for a guest of srv, and mainRead for srv, its guest main.
const (
	guestRead = "user root\nproxyjump host.srv\n"
	mainRead  = "user root\nhostname main.srv\nproxyjump host.srv\n"
)

// host is srv on the tailnet at 100.64.0.7, and at its router's public address and port where that
// does not answer.
func host() sshcfg.Host {
	return sshcfg.Host{Name: "srv", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "203.0.113.7", Port: 22022}
}

func TestTextNamesTheTailnetAddressAndTheFallback(t *testing.T) {
	t.Parallel()
	text, err := ssh.Text(t.Context(), textMachine(), "/h", nil, []sshcfg.Host{host()})
	for _, want := range []string{"HostName 100.64.0.7\n", "HostName 203.0.113.7\n", "Host srv\n    HostName main.srv\n", "Host *.srv\n    ProxyJump host.srv\n"} {
		if err != nil || !strings.Contains(text, want) {
			t.Errorf("Text = %q, %v; want %q", text, err, want)
		}
	}
}

func TestTextAcceptsEitherEndOfAHost(t *testing.T) {
	t.Parallel()
	for _, read := range []string{"user root\nhostname 100.64.0.7\nport 22\n", "user root\nhostname 203.0.113.7\nport 22022\n"} {
		m := textMachine()
		m.Results["ssh -T -G -F /tmp/x/whole host.srv"] = effecttest.Result{Out: []byte(read)}
		if _, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{host()}); err != nil {
			t.Errorf("Text of %q = %v, want none", read, err)
		}
	}
}

func TestTextAcceptsACloudHostWhoseNameHasUpperCase(t *testing.T) {
	t.Parallel()
	h := sshcfg.Host{Name: "srv", Fallback: "Box.Example.com", Port: 22}
	m := textMachine()
	m.Results["ssh -T -G -F /tmp/x/whole host.srv"] = effecttest.Result{Out: []byte("user root\nhostname box.example.com\nport 22\n")}
	if _, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{h}); err != nil {
		t.Errorf("Text = %v, want none: ssh prints a host name in lower case", err)
	}
}

func TestTextRefusesAHostThatSSHLogsInAsAnotherUser(t *testing.T) {
	t.Parallel()
	m := textMachine()
	m.Results["ssh -T -G -F /tmp/x/whole host.srv"] = effecttest.Result{Out: []byte("user me\nhostname 203.0.113.7\nport 22022\n")}
	_, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{host()})
	if err == nil || !strings.Contains(err.Error(), "ssh reads host.srv as user me") {
		t.Errorf("Text = %v, want a refusal of the user", err)
	}
}

func TestTextRefusesAHostThatSSHReadsElsewhere(t *testing.T) {
	t.Parallel()
	for _, read := range []string{"hostname 10.99.56.1\nport 22", "hostname 203.0.113.7\nport 22",
		"hostname 100.64.0.7\nport 22022", "hostname srv.local\nport 22"} {
		m := textMachine()
		m.Results["ssh -T -G -F /tmp/x/whole host.srv"] = effecttest.Result{Out: []byte("user root\n" + read + "\n")}
		_, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{host()})
		if err == nil || !strings.Contains(err.Error(), "ssh reads host.srv as hostname") {
			t.Errorf("Text of %q = %v, want a refusal of srv's end", read, err)
		}
		if _, ok := m.Files["/tmp/x/user"]; ok {
			t.Error("Text wrote the user's config with none there")
		}
	}
}

func TestTextRefusesAGuestThatSSHReadsAtAnotherName(t *testing.T) {
	t.Parallel()
	m := textMachine()
	m.Results["ssh -T -G -F /tmp/x/new probe.srv"] = effecttest.Result{Out: []byte("user root\nproxyjump host.srv\nhostname db.example.com\n")}
	_, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{host()})
	if err == nil || !strings.Contains(err.Error(), "ssh reads probe.srv as hostname db.example.com") {
		t.Errorf("Text = %v, want a refusal of the guest's hostname", err)
	}
}

func TestTextRefusesAGuestThatSSHDoesNotJumpThroughItsHost(t *testing.T) {
	t.Parallel()
	m := textMachine()
	m.Results["ssh -T -G -F /tmp/x/new probe.srv"] = effecttest.Result{Out: []byte("user root\nproxyjump other\n")}
	_, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{host()})
	if err == nil || !strings.Contains(err.Error(), "ssh reads probe.srv as proxyjump other") {
		t.Errorf("Text = %v, want a refusal of the guest's jump", err)
	}
}

// host.srv matches *.srv too, so a config that lost the host's ProxyJump none jumps through itself.
func TestTextRefusesAHostThatSSHReachesByAJump(t *testing.T) {
	t.Parallel()
	m := textMachine()
	m.Results["ssh -T -G -F /tmp/x/new host.srv"] = effecttest.Result{Out: []byte("user root\nproxyjump host.srv\n")}
	_, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{host()})
	if err == nil || !strings.Contains(err.Error(), "ssh reads host.srv as proxyjump host.srv") {
		t.Errorf("Text = %v, want a refusal of the host's jump", err)
	}
}

func TestTextRefusesANameThatSSHReadsAsAnotherGuest(t *testing.T) {
	t.Parallel()
	for read, want := range map[string]string{
		"user root\nhostname db.srv\nproxyjump host.srv\n": "ssh reads srv as hostname db.srv",
		"user root\nhostname 203.0.113.7\nport 22022\n":    "ssh reads srv as proxyjump",
	} {
		m := textMachine()
		m.Results["ssh -T -G -F /tmp/x/whole srv"] = effecttest.Result{Out: []byte(read)}
		_, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{host()})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Text of %q = %v, want %q", read, err, want)
		}
	}
}

func TestTextRefusesAUsersHostForTheHostOrItsGuests(t *testing.T) {
	t.Parallel()
	for _, own := range []string{"Host host.srv\n", "Host srv\n", "Host *.srv\n"} {
		m := textMachine()
		m.Files["/h/.ssh/config"] = []byte(own + "    User other\n")
		if _, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{host()}); err == nil || !strings.Contains(err.Error(), "line 1 of ~/.ssh/config") {
			t.Errorf("Text with %q = %v, want the own Host refused", own, err)
		}
	}
}

func TestTextChecksTheUsersConfigWithoutItsInclude(t *testing.T) {
	t.Parallel()
	m := textMachine()
	m.Files["/h/.ssh/config"] = []byte("Include /etc/ws/ssh_config\nHost *\n    User me\n")
	if _, err := ssh.Text(t.Context(), m, "/h", nil, []sshcfg.Host{host()}); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files["/tmp/x/user"]); got != "\nHost *\n    User me\n" {
		t.Errorf("the user's config as ssh checked it = %q, want it without the Include", got)
	}
}
