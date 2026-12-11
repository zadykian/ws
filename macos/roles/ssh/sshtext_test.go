package ssh_test

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/roles/ssh"
)

// textMachine answers the checks of Text for the host ws, with ssh happy: it reads ws and a guest
// of ws.
func textMachine() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["mktemp -d"] = effecttest.Result{Out: []byte("/tmp/x\n")}
	m.Results["rm -rf /tmp/x"] = effecttest.Result{}
	for _, file := range []string{"new", "whole"} {
		m.Results["ssh -T -G -F /tmp/x/"+file+" ws"] = effecttest.Result{}
		m.Results["ssh -T -G -F /tmp/x/"+file+" probe.ws"] = effecttest.Result{Out: []byte(guestRead)}
	}
	return m
}

// guestRead is what ssh -G prints for a guest of ws.
const guestRead = "user root\nproxyjump ws\n"

// host is ws on the tailnet at 100.64.0.7, and at ws.local on the LAN where that does not answer.
func host() sshcfg.Host {
	return sshcfg.Host{Name: "ws", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "ws.local", Port: 22}
}

func TestTextNamesTheTailnetAddressAndTheFallback(t *testing.T) {
	text, err := ssh.Text(t.Context(), textMachine(), "/h", []sshcfg.Host{host()})
	for _, want := range []string{"HostName 100.64.0.7\n", "HostName ws.local\n", "Host *.ws\n    ProxyJump ws\n"} {
		if err != nil || !strings.Contains(text, want) {
			t.Errorf("Text = %q, %v; want %q", text, err, want)
		}
	}
}

func TestTextAcceptsEitherEndOfAHost(t *testing.T) {
	for _, read := range []string{"user root\nhostname 100.64.0.7\nport 22\n", "user root\nhostname ws.local\nport 22\n"} {
		m := textMachine()
		m.Results["ssh -T -G -F /tmp/x/whole ws"] = effecttest.Result{Out: []byte(read)}
		if _, err := ssh.Text(t.Context(), m, "/h", []sshcfg.Host{host()}); err != nil {
			t.Errorf("Text of %q = %v, want none", read, err)
		}
	}
}

func TestTextAcceptsACloudHostWhoseNameHasUpperCase(t *testing.T) {
	h := sshcfg.Host{Name: "ws", Fallback: "Box.Example.com", Port: 22}
	m := textMachine()
	m.Results["ssh -T -G -F /tmp/x/whole ws"] = effecttest.Result{Out: []byte("user root\nhostname box.example.com\nport 22\n")}
	if _, err := ssh.Text(t.Context(), m, "/h", []sshcfg.Host{h}); err != nil {
		t.Errorf("Text = %v, want none: ssh prints a host name in lower case", err)
	}
}

func TestTextRefusesAHostThatSSHLogsInAsAnotherUser(t *testing.T) {
	m := textMachine()
	m.Results["ssh -T -G -F /tmp/x/whole ws"] = effecttest.Result{Out: []byte("user me\nhostname ws.local\nport 22\n")}
	_, err := ssh.Text(t.Context(), m, "/h", []sshcfg.Host{host()})
	if err == nil || !strings.Contains(err.Error(), "ssh reads ws as user me") {
		t.Errorf("Text = %v, want a refusal of the user", err)
	}
}

func TestTextRefusesAHostThatSSHReadsElsewhere(t *testing.T) {
	for _, read := range []string{"hostname 10.99.7.1\nport 22", "hostname ws.local\nport 2222", "hostname 100.64.0.7\nport 2222"} {
		m := textMachine()
		m.Results["ssh -T -G -F /tmp/x/whole ws"] = effecttest.Result{Out: []byte("user root\n" + read + "\n")}
		_, err := ssh.Text(t.Context(), m, "/h", []sshcfg.Host{host()})
		if err == nil || !strings.Contains(err.Error(), "ssh reads ws as hostname") {
			t.Errorf("Text of %q = %v, want a refusal of ws's end", read, err)
		}
		if _, ok := m.Files["/tmp/x/user"]; ok {
			t.Error("Text wrote the user's config with none there")
		}
	}
}

func TestTextRefusesAGuestThatSSHReadsAtAnotherName(t *testing.T) {
	m := textMachine()
	m.Results["ssh -T -G -F /tmp/x/new probe.ws"] = effecttest.Result{Out: []byte("user root\nproxyjump ws\nhostname db.example.com\n")}
	_, err := ssh.Text(t.Context(), m, "/h", []sshcfg.Host{host()})
	if err == nil || !strings.Contains(err.Error(), "ssh reads probe.ws as hostname db.example.com") {
		t.Errorf("Text = %v, want a refusal of the guest's hostname", err)
	}
}

func TestTextRefusesAGuestThatSSHDoesNotJumpThroughItsHost(t *testing.T) {
	m := textMachine()
	m.Results["ssh -T -G -F /tmp/x/new probe.ws"] = effecttest.Result{Out: []byte("user root\nproxyjump other\n")}
	_, err := ssh.Text(t.Context(), m, "/h", []sshcfg.Host{host()})
	if err == nil || !strings.Contains(err.Error(), "ssh reads probe.ws as proxyjump other") {
		t.Errorf("Text = %v, want a refusal of the guest's jump", err)
	}
}

func TestTextRefusesAUsersHostForTheHostOrItsGuests(t *testing.T) {
	for _, own := range []string{"Host ws\n", "Host *.ws\n"} {
		m := textMachine()
		m.Files["/h/.ssh/config"] = []byte(own + "    User other\n")
		if _, err := ssh.Text(t.Context(), m, "/h", []sshcfg.Host{host()}); err == nil || !strings.Contains(err.Error(), "line 1 of ~/.ssh/config") {
			t.Errorf("Text with %q = %v, want the own Host refused", own, err)
		}
	}
}

func TestTextChecksTheUsersConfigWithoutItsInclude(t *testing.T) {
	m := textMachine()
	m.Files["/h/.ssh/config"] = []byte("Include /etc/ws/ssh_config\nHost *\n    User me\n")
	if _, err := ssh.Text(t.Context(), m, "/h", []sshcfg.Host{host()}); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files["/tmp/x/user"]); got != "\nHost *\n    User me\n" {
		t.Errorf("the user's config as ssh checked it = %q, want it without the Include", got)
	}
}
