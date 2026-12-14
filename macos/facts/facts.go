// Package facts reads what the Mac's specs are filled with: the user, the home and each server's
// values, which the Mac's ws unit hands to its units.
package facts

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/fresh"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/internal/vm"
	"github.com/zadykian/ws/macos/roles/devtools"
	"github.com/zadykian/ws/macos/roles/git"
	"github.com/zadykian/ws/macos/roles/ssh"
	"github.com/zadykian/ws/macos/roles/tailscale"
	"github.com/zadykian/ws/macos/values"
)

// Mac is the data of the Mac's specs. A spec names a field as {{ .User }}.
type Mac struct {
	// User is the account that ws runs as, and Home its home.
	User, Home string
	// VM is true on a virtual machine, which has no Secure Enclave: seward's keys go in a file there.
	VM bool
	// Servers holds each server of servers/, by name.
	Servers []Server
	// SSH and Git are the texts of their files in /etc/ws, which their units write.
	SSH SSH
	Git Git
	// Secrets is the secrets' tools that mise installed for the tree.
	Secrets Secrets
	// Ikeward is ikeward as mise installed it for the tree.
	Ikeward Ikeward
	// Zsh is the shell's tools that mise installed for the tree.
	Zsh Zsh
	// Fresh is the Fresh editor as mise installed it for the tree.
	Fresh Fresh
	// LSP is the language servers that Fresh's config starts, at the Mac's paths.
	LSP fresh.Servers
	// Lazygit is lazygit's tools that mise installed for the tree.
	Lazygit Lazygit
}

// OS names the system that the templates render for, as Go spells it. Ubuntu's values give linux
// by the same name, so that a template both sides share tells them apart.
func (Mac) OS() string { return "darwin" }

// SSH is /etc/ws/ssh_config's text, checked as ssh reads it, and the seward that mise installed for
// the tree, which its unit copies into /usr/local/bin.
type SSH struct {
	Config string
	// SewardFrom is mise's seward, or empty where mise has none: seward's unit alone fails then.
	SewardFrom string
}

// Git is git's files in /etc/ws, and the gh that mise installed for the tree, which its unit copies
// into /usr/local/bin.
type Git struct {
	git.Texts
	// GhFrom is mise's gh, or empty where mise has none: gh's unit alone fails then.
	GhFrom string
}

// Secrets is fnox and age-plugin-yubikey as mise installed them for the tree, which their units copy
// into /usr/local/bin. fnox runs the plugin from PATH, and the user runs fnox by hand. A path is
// empty where mise has none: that tool's unit alone fails then.
type Secrets struct {
	FnoxFrom, PluginFrom string
}

// Ikeward is ikeward as mise installed it for the tree, which its unit copies into /usr/local/sbin.
// From is empty where mise has none: that unit alone fails then.
type Ikeward struct {
	From string
}

// Zsh is starship and atuin as mise installed them for the tree, which their units copy into
// /usr/local/bin, where the zshrc runs them. Each is empty where mise has none: its unit alone
// fails then.
type Zsh struct {
	StarshipFrom, AtuinFrom string
}

// Fresh is the Fresh editor as mise installed it for the tree, which its unit copies into
// /usr/local/bin, as root runs Fresh under sudo. From is empty where mise has none: that unit alone
// fails then.
type Fresh struct {
	From string
}

// Lazygit is delta as mise installed it for the tree, which its unit copies into /usr/local/bin,
// where lazygit's pager runs it. DeltaFrom is empty where mise has none: that unit alone fails then.
type Lazygit struct {
	DeltaFrom string
}

// Server is one server's values.
type Server struct {
	Name string
	values.Conf
}

// Read reads the facts from the environment and from each server's file. A refusal of one, or a
// config that ssh refuses, fails the read, and mise stops before a change. A Mac with no server yet
// reads none.
func Read(ctx context.Context, m effect.Machine, getenv func(string) string, pwd string) (Mac, error) {
	f := Mac{User: getenv("USER"), Home: getenv("HOME")}
	if f.User == "" || !path.IsAbs(f.Home) {
		return Mac{}, fmt.Errorf("USER %q and HOME %q name no user: run it from the user's own shell", f.User, f.Home)
	}
	f.VM = vm.Present(ctx, m)
	fleet := values.ReadFleet(m, values.ServersDir(getenv, pwd))
	var err error
	if f.Servers, err = serversOf(fleet); err != nil {
		return Mac{}, err
	}
	if f.SSH, err = f.readSSH(ctx, m); err != nil {
		return Mac{}, err
	}
	f.SSH.SewardFrom = toolFrom(ctx, m, "seward")
	f.Git = Git{Texts: git.TextsOf(f.Home), GhFrom: toolFrom(ctx, m, "gh")}
	f.Secrets = Secrets{FnoxFrom: toolFrom(ctx, m, "fnox"), PluginFrom: toolFrom(ctx, m, "age-plugin-yubikey")}
	f.Ikeward = Ikeward{From: toolFrom(ctx, m, "ikeward")}
	f.Zsh = Zsh{StarshipFrom: toolFrom(ctx, m, "starship"), AtuinFrom: toolFrom(ctx, m, "atuin")}
	f.Fresh = Fresh{From: toolFrom(ctx, m, "fresh")}
	f.LSP = devtools.Servers(f.Home, func(name string) string { return toolFrom(ctx, m, name) })
	f.Lazygit = Lazygit{DeltaFrom: toolFrom(ctx, m, "delta")}
	return f, nil
}

// Servers reads each server's file in dir, the servers' directory, by name. It runs the whole check
// of the values: a bad value, a bad name or a clash between two servers fails it, naming each server
// it refuses. A Mac with no server yet has none.
func Servers(m effect.Machine, dir string) ([]Server, error) {
	return serversOf(values.ReadFleet(m, dir))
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
// the app lists one, and else at its fallback: NAME.local on the LAN, WS_REMOTE for a cloud VM.
func (f Mac) readSSH(ctx context.Context, m effect.Machine) (SSH, error) {
	tailnet := tailscale.Read(ctx, m)
	hosts := make([]sshcfg.Host, 0, len(f.Servers))
	for _, s := range f.Servers {
		h := sshcfg.Host{Name: s.Name, Fallback: s.Name + ".local", Port: 22}
		if s.Target == "cloud" {
			h.Fallback = s.Remote
			h.Port, _ = strconv.Atoi(s.RemoteSSHPort)
		}
		if n, ok := tailnet.Host(s.Name); ok {
			h.Tailnet = n.Addr
		}
		hosts = append(hosts, h)
	}
	text, err := ssh.Text(ctx, m, f.Home, hosts)
	return SSH{Config: text}, err
}

// toolFrom returns where mise installed the tool name for the tree, as the user's mise finds it,
// which is on no shell's PATH. A mise that has none yet gives none.
func toolFrom(ctx context.Context, m effect.Machine, name string) string {
	out, err := m.Run(ctx, "mise", "-C", "/opt/ws/macos", "which", name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
