// Package facts reads what the Mac's ws unit fills its units' specs with: the user, the home, the
// cards and each server's values.
package facts

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/fresh"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/internal/card"
	"github.com/zadykian/ws/macos/internal/vm"
	"github.com/zadykian/ws/macos/roles/devtools"
	"github.com/zadykian/ws/macos/roles/git"
	"github.com/zadykian/ws/macos/roles/ssh"
	"github.com/zadykian/ws/macos/roles/tailscale"
	"github.com/zadykian/ws/macos/values"
)

// RunDir is the directory that mise runs in on the Mac: the Mac's roles, in the tree.
const RunDir = setup.TreeDir + "/macos"

// Mac is the data of the Mac's specs. A spec names a field as {{ .User }}.
type Mac struct {
	// User is the account that ws runs as, and Home its home.
	User, Home string
	// VM is true on a virtual machine, which holds no login of gh's or Tailscale's: their units are off.
	VM bool
	// Cards are the keys of WS_KEYS that a YubiKey holds, by which the Mac logs in.
	Cards loginkeys.List
	// Servers holds each server of servers/, by name.
	Servers []Server
	// SSH and Git are the texts of their files in /etc/ws, which their units write.
	SSH SSH
	Git git.Texts
	// ToolPath returns where mise installed a tool for the tree, a path of the user's on no shell's
	// PATH. A tool that mise lacks gives none, and the unit that copies it fails as it applies.
	ToolPath func(name string) string
	// LSP is the language servers that Fresh's config starts, at the Mac's paths.
	LSP fresh.Servers
}

// OS names the system that the templates render for, as Go spells it. Ubuntu's values give linux
// by the same name, so that a template both sides share tells them apart.
func (Mac) OS() string { return "darwin" }

// SSH is /etc/ws/ssh_config's text, checked as ssh reads it.
type SSH struct {
	Config string
}

// Server is one server's values.
type Server struct {
	Name string
	values.Conf
}

// Read reads the facts from the environment and from each server's file. A refusal of either, or a
// config that ssh refuses, fails the read, and mise stops before a change. A Mac with no server yet
// reads none.
func Read(ctx context.Context, m effect.Machine, getenv func(string) string, pwd string) (Mac, error) {
	f := Mac{User: getenv("USER"), Home: getenv("HOME")}
	if f.User == "" || !path.IsAbs(f.Home) {
		return Mac{}, fmt.Errorf("USER %q and HOME %q name no user: run it from the user's own shell", f.User, f.Home)
	}
	f.VM = vm.Present(ctx, m)
	var err error
	if f.Cards, err = card.Read(getenv); err != nil {
		return Mac{}, err
	}
	fleet := values.ReadFleet(m, values.ServersDir(getenv, pwd))
	if f.Servers, err = serversOf(fleet); err != nil {
		return Mac{}, err
	}
	if f.SSH, err = f.readSSH(ctx, m); err != nil {
		return Mac{}, err
	}
	if f.Git, err = git.TextsOf(m, f.Home, f.Cards); err != nil {
		return Mac{}, err
	}
	f.ToolPath = func(name string) string { return toolFrom(ctx, m, name) }
	f.LSP = devtools.Servers(f.Home, f.ToolPath)
	return f, nil
}

// serversOf returns the servers that nothing refuses, with the refusal of each that something does.
func serversOf(fleet values.Fleet) ([]Server, error) {
	if fleet.NamesErr != nil {
		return nil, fleet.NamesErr
	}
	var servers []Server
	for _, s := range fleet.Accepted() {
		servers = append(servers, Server{Name: s.Name, Conf: s.Conf})
	}
	return servers, fleet.Refused()
}

// readSSH returns ssh's text, a block for each host. A host is at its node on the tailnet where
// the app lists one, and else at its fallback, WS_PUBLIC_ADDRESS at WS_PUBLIC_SSH_PORT, which
// every server's file names.
func (f Mac) readSSH(ctx context.Context, m effect.Machine) (SSH, error) {
	tailnet := tailscale.Read(ctx, m)
	hosts := make([]sshcfg.Host, 0, len(f.Servers))
	for _, s := range f.Servers {
		port, _ := strconv.Atoi(s.PublicSSHPort)
		h := sshcfg.Host{Name: s.Name, Fallback: s.PublicAddress, Port: port}
		if n, ok := tailnet.Host(s.Name); ok {
			h.Tailnet = n.Addr
		}
		hosts = append(hosts, h)
	}
	text, err := ssh.Text(ctx, m, f.Home, f.Cards, hosts)
	return SSH{Config: text}, err
}

// toolFrom returns where the mise that setup installs put the tool name for the tree, a path that
// is on no shell's PATH. A mise that has none yet gives none.
func toolFrom(ctx context.Context, m effect.Machine, name string) string {
	out, err := m.Run(ctx, setup.MisePath, "-C", RunDir, "which", name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
