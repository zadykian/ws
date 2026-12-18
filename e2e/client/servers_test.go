package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// conf writes ws's server file: a LAN host at slot 0, behind its router's public address and port.
func (m *mac) conf(t *testing.T) {
	ctx := t.Context()
	e2e.Fatal(t, e2e.Run(ctx, "mkdir", "-p", m.home+"/.ssh").Exits(0))
	e2e.Fatal(t, confWrite(ctx, "/etc/ws", "ws",
		"WS_TARGET: lan\nWS_PUBLIC_ADDRESS: 203.0.113.7\nWS_PUBLIC_SSH_PORT: 22022\n"))
	// A config of the user's own, which mise bootstrap keeps a copy of as it adds the Include.
	config := m.home + "/.ssh/config"
	if _, err := os.Stat(config); err != nil {
		e2e.Fatal(t, os.WriteFile(config, []byte("Host *\n    ServerAliveInterval 60\n"), 0o600))
	}
}

// server prints ws's values with a second server's file beside ws's, which must pass. The second
// sits behind ws's router at a port of its own.
func (m *mac) server(t *testing.T) {
	ctx := t.Context()
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		e2e.Run(ctx, "sudo", "rm", "-rf", "/etc/ws/servers/lab")
	})
	e2e.Fatal(t, confWrite(ctx, "/etc/ws", "lab", "WS_SLOT: 1\nWS_PUBLIC_ADDRESS: 203.0.113.7\nWS_PUBLIC_SSH_PORT: 22023\n"))
	if err := joined(ctx, ws, "macos", "values", "print", "--server", "ws").Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("ws macos values print --server ws failed with a second server beside it: %w", err))
	}
}

// cidata runs ws macos servers add on volumes that diskutil reads: a FAT volume labelled CIDATA
// passes. One of another label, a folder inside the volume and the volume's device node are
// refused. The add then stops before any write: this build is no release's, and a release's build
// finds no ~/.ssh/ws-auth.pub before seward's case. So it proves diskutil's keys on macOS.
func (m *mac) cidata(t *testing.T) {
	ctx := t.Context()
	made, err := os.MkdirTemp("", "cidata")
	e2e.Fatal(t, err)
	// The real path, as diskutil names the mount by it, and macOS's temporary directory is under a
	// link.
	tmp, err := filepath.EvalSymlinks(made)
	e2e.Fatal(t, err)
	e2e.Cleanup(t, 2*time.Minute, func(ctx context.Context) {
		mounts, _ := filepath.Glob(tmp + "/mnt-*")
		for _, mount := range mounts {
			e2e.Run(ctx, "hdiutil", "detach", "-force", mount)
		}
		_ = os.RemoveAll(tmp)
	})

	for _, label := range []string{"CIDATA", "OTHER"} {
		e2e.Fatal(t, volume(ctx, tmp, label))
	}
	e2e.Fatal(t, e2e.Run(ctx, "mkdir", tmp+"/mnt-CIDATA/sub").Exits(0))
	e2e.Fatal(t, refused(ctx, tmp+"/mnt-CIDATA", "no release's build", "ws-auth.pub is missing"))
	e2e.Fatal(t, refused(ctx, tmp+"/mnt-OTHER", "is not a FAT volume labelled CIDATA"))
	e2e.Fatal(t, refused(ctx, tmp+"/mnt-CIDATA/sub", "is inside volume CIDATA", "is not a FAT volume labelled CIDATA"))
	// diskutil answers for a device node with the volume's mount point, so the node is refused as
	// inside it, whatever diskutil answers for a folder.
	df := e2e.Run(ctx, "df", tmp+"/mnt-CIDATA")
	e2e.Fatal(t, df.Exits(0))
	lines := strings.Split(df.Text(), "\n")
	if len(lines) < 2 || len(strings.Fields(lines[1])) == 0 {
		e2e.Fatal(t, fmt.Errorf("df names no device of %s/mnt-CIDATA:\n%s", tmp, df.Stdout))
	}
	e2e.Fatal(t, refused(ctx, strings.Fields(lines[1])[0], "is inside volume CIDATA"))
}

// volume attaches a new FAT image labelled label at tmp/mnt-LABEL.
func volume(ctx context.Context, tmp, label string) error {
	for _, args := range [][]string{
		{"hdiutil", "create", "-quiet", "-size", "8m", "-fs", "MS-DOS", "-volname", label, "-o", tmp + "/" + label + ".dmg"},
		{"mkdir", tmp + "/mnt-" + label},
		{"hdiutil", "attach", "-quiet", "-nobrowse", "-mountpoint", tmp + "/mnt-" + label, tmp + "/" + label + ".dmg"},
	} {
		if err := e2e.Run(ctx, args...).Exits(0); err != nil {
			return err
		}
	}
	return nil
}

// refused holds where servers add on the path exits 1, with one of the whys in what it prints.
func refused(ctx context.Context, at string, whys ...string) error {
	r := joined(ctx, ws, "macos", "servers", "add", "lab2", "--target", "metal", "--volume", at,
		"--address", "203.0.113.7", "--port", "22024")
	if err := r.Exits(1); err != nil {
		return err
	}
	for _, why := range whys {
		if strings.Contains(r.Stdout, why) {
			return nil
		}
	}
	return fmt.Errorf("servers add --target metal --volume %s printed none of %q:\n%s", at, whys, r.Stdout)
}

// valuesCheck checks that the frame's check of the values fails the plan of mise bootstrap, and
// names the key and its file, as ws macos values check does.
func (m *mac) valuesCheck(t *testing.T) {
	ctx := t.Context()
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		_ = confSet(ctx, "/etc/ws", "ws", "WS_PUBLIC_SSH_PORT: 22022")
	})
	e2e.Fatal(t, confSet(ctx, "/etc/ws", "ws", "WS_PUBLIC_SSH_PORT"))
	plan := m.mise("bootstrap", "plan").Run(ctx)
	e2e.Error(t, ended(plan))
	if refusal := "servers/ws/values.yml: every server needs WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT: " +
		"add WS_PUBLIC_SSH_PORT"; plan.Code == 0 || !strings.Contains(plan.Stdout, refusal) {
		e2e.Error(t, fmt.Errorf("mise bootstrap's plan exited %d, where a failure and the pair's refusal, %q, were due",
			plan.Code, refusal))
	}
	e2e.Fatal(t, confSet(ctx, "/etc/ws", "ws", "WS_PUBLIC_SSH_PORT: 22022"))
	if err := m.mise("bootstrap", "plan").Run(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan with the port back failed: %w", err))
	}
}

// second sets up a second server, lab, a cloud VM, beside ws on the LAN.
func (m *mac) second(t *testing.T) {
	ctx := t.Context()
	lab := "WS_SLOT: 1\nWS_TARGET: cloud\nWS_PUBLIC_ADDRESS: localhost\nWS_PUBLIC_SSH_PORT: 22022\n"
	e2e.Fatal(t, confWrite(ctx, "/etc/ws", "lab", lab))
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("mise bootstrap with lab failed: %w", err))
	}
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan after the bootstrap with lab: %w", err))
	}

	// ssh gives each host its fallback, as the runner has no tailnet. host.lab's port is its own,
	// apart from the guests' 22, so the order of the blocks shows.
	for _, c := range []struct{ host, want string }{
		{"host.lab", "localhost:22022"}, {"host.ws", "203.0.113.7:22022"}, {"lab", "main.lab:22"},
	} {
		if end, err := endOf(ctx, c.host); err != nil {
			e2e.Error(t, err)
		} else if err := e2e.Equal(end, c.want); err != nil {
			e2e.Error(t, fmt.Errorf("ssh -G gives %s its HostName and Port: %w", c.host, err))
		}
	}

	e2e.Fatal(t, m.mark())
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("a second mise bootstrap with lab failed: %w", err))
	}
	e2e.Error(t, m.noSudo(t, "a second mise bootstrap with lab"))
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan with lab: %w", err))
	}
}

// endOf gives the HostName and Port that ssh -G gives the host, as HOST:PORT, the last line of
// each where it prints more. Its error is that of an ssh that did not run to its end.
func endOf(ctx context.Context, host string) (string, error) {
	r := e2e.Run(ctx, "ssh", "-T", "-G", host)
	if err := ended(r); err != nil {
		return "", err
	}
	var name, port string
	for line := range strings.Lines(r.Stdout) {
		f := strings.Fields(line)
		switch {
		case len(f) > 1 && f[0] == "hostname":
			name = f[1]
		case len(f) > 1 && f[0] == "port":
			port = f[1]
		}
	}
	return name + ":" + port, nil
}

// remove removes the second server: its files and the lines of its host and guests in known_hosts
// go, and ws's stay.
func (m *mac) remove(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	// known_hosts holds an entry for each server's host, under host.NAME, and for its guest main,
	// under main.NAME, as ssh's first connections write them.
	e2e.Fatal(t, e2e.Run(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "lab", "-f", dir+"/host-key").Exits(0))
	pub, err := read(dir + "/host-key.pub")
	e2e.Fatal(t, err)
	f := strings.Fields(pub)
	key := strings.Join(f[:min(2, len(f))], " ")
	var entries strings.Builder
	for _, host := range []string{"host.lab", "main.lab", "host.ws", "main.ws"} {
		entries.WriteString(host + " " + key + "\n")
	}
	e2e.Fatal(t, appendTo(m.home+"/.ssh/known_hosts", entries.String()))

	if err := shown(ctx, ws, "macos", "servers", "remove", "lab").Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("ws macos servers remove lab failed: %w", err))
	}
	if exists("/etc/ws/servers/lab") {
		e2e.Error(t, errors.New("/etc/ws/servers/lab is still there"))
	}
	if !isFile("/etc/ws/servers/ws/values.yml") {
		e2e.Error(t, errors.New("the server ws's values.yml is gone"))
	}
	config, err := read("/etc/ws/ssh_config")
	e2e.Error(t, err)
	if lineIn(config, "Host lab") || lineIn(config, "Host host.lab") {
		e2e.Error(t, errors.New("/etc/ws/ssh_config still has a Host of lab"))
	}
	for _, host := range []string{"Host ws", "Host host.ws"} {
		if !lineIn(config, host) {
			e2e.Error(t, fmt.Errorf("/etc/ws/ssh_config lost its %s", host))
		}
	}
	for _, c := range []struct {
		host string
		kept bool
	}{{"host.lab", false}, {"main.lab", false}, {"host.ws", true}, {"main.ws", true}} {
		r := e2e.Run(ctx, "ssh-keygen", "-F", c.host)
		if err := ended(r); err != nil {
			e2e.Error(t, err)
		} else if found := r.Code == 0; found != c.kept {
			e2e.Error(t, fmt.Errorf("known_hosts holds %s: got %t, want %t", c.host, found, c.kept))
		}
	}
	list := e2e.Run(ctx, ws, "macos", "servers", "list")
	e2e.Error(t, ended(list))
	var names []string
	for i, line := range strings.Split(list.Text(), "\n") {
		if f := strings.Fields(line); i > 0 {
			names = append(names, strings.Join(f[:min(1, len(f))], ""))
		}
	}
	if err := e2e.Equal(strings.Join(names, "\n"), "ws"); err != nil {
		e2e.Error(t, fmt.Errorf("ws macos servers lists more than ws: %w", err))
	}

	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan with ws alone: %w", err))
	}
}

// appendTo adds text at the end of the file, which it makes where there is none, as >> does.
func appendTo(path, text string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // a case writes the paths it names
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
