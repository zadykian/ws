package facts

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/internal/tscli/tsclitest"
	"github.com/zadykian/ws/macos/values"
)

// env is the process's environment of a user v, with no WS_SERVERS.
func env(k string) string {
	return map[string]string{"USER": "v", "HOME": "/Users/v"}[k]
}

// mac is a machine with a file for each server, its text by name. ssh takes each server's block, and
// mise has no gh yet.
func mac(servers map[string]string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["mktemp -d"] = effecttest.Result{Out: []byte("/tmp/x\n")}
	m.Results["rm -rf /tmp/x"] = effecttest.Result{}
	m.Dirs["/etc/ws/servers"] = 0o755
	for name, text := range servers {
		m.Dirs["/etc/ws/servers/"+name] = 0o755
		m.Files["/etc/ws/servers/"+name+"/values.yml"] = []byte(text)
		for _, file := range []string{"new", "whole"} {
			m.Results["ssh -T -G -F /tmp/x/"+file+" host."+name] = effecttest.Result{}
			m.Results["ssh -T -G -F /tmp/x/"+file+" "+name] = effecttest.Result{
				Out: []byte("user root\nhostname main." + name + "\nproxyjump host." + name + "\n")}
			m.Results["ssh -T -G -F /tmp/x/"+file+" probe."+name] = effecttest.Result{Out: []byte("user root\nproxyjump host." + name + "\n")}
		}
	}
	return m
}

func TestReadListsEachServer(t *testing.T) {
	m := mac(map[string]string{
		"ws":  values.Text("WS_SLOT", "0"),
		"lab": values.Text("WS_SLOT", "1", "WS_TARGET", "cloud", "WS_REMOTE", "198.51.100.7", "WS_REMOTE_SSH_PORT", "22"),
	})
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil {
		t.Fatal(err)
	}
	if f.User != "v" || f.Home != "/Users/v" || len(f.Servers) != 2 {
		t.Fatalf("facts = %+v, want v, /Users/v and two servers", f)
	}
	lab, ws := f.Servers[0], f.Servers[1]
	if lab.Name != "lab" || lab.Slot != "1" || lab.Remote != "198.51.100.7" || ws.Name != "ws" {
		t.Errorf("servers = %+v, want lab at slot 1, then ws", f.Servers)
	}
}

func TestReadRefusesAClash(t *testing.T) {
	m := mac(map[string]string{"ws": values.Text("WS_SLOT", "1"), "lab": values.Text("WS_SLOT", "1")})
	if _, err := Read(t.Context(), m, env, "/p"); err == nil || !strings.Contains(err.Error(), "WS_SLOT=1") {
		t.Errorf("read = %v, want the clash of the slot", err)
	}
}

func TestReadRefusesABadValue(t *testing.T) {
	m := mac(map[string]string{"ws": values.Text("WS_SLOT", "99")})
	if _, err := Read(t.Context(), m, env, "/p"); err == nil || !strings.Contains(err.Error(), "server ws") {
		t.Errorf("read = %v, want server ws refused", err)
	}
}

func TestReadWithoutServers(t *testing.T) {
	m := mac(nil)
	delete(m.Dirs, "/etc/ws/servers")
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || f.User != "v" || len(f.Servers) != 0 || strings.Contains(f.SSH.Config, "Host ") {
		t.Errorf("read = %+v, %v; want the user, no server and no host", f, err)
	}
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "run ssh -T -G") {
			t.Errorf("read ran %q, want no check of no host", c)
		}
	}
}

// statusLine is the app's command line for the status, as the test machine keys it.
var statusLine = tsclitest.Line("status", "--json")

// tailnetOf gives the app's status with one tagged node of each name, at an address from 100.64.0.7
// on.
func tailnetOf(m *effecttest.Machine, names ...string) {
	s := tailnet.Status{BackendState: tailnet.Running, Peer: map[string]tailnet.Peer{}}
	for i, n := range names {
		s.Peer[fmt.Sprintf("k%d", i)] = tailnet.Peer{HostName: n, Tags: []string{tailnet.HostTag}, Online: true,
			TailscaleIPs: []string{fmt.Sprintf("100.64.0.%d", 7+i)}, CurAddr: "198.51.100.7:41641"}
	}
	m.Results[statusLine] = effecttest.Result{Out: tsclitest.StatusJSON(s)}
}

func TestSSHFactsMatchSshcfg(t *testing.T) {
	m := mac(map[string]string{"ws": values.Text("WS_SLOT", "0")})
	tailnetOf(m, "ws")
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil {
		t.Fatal(err)
	}
	want := sshcfg.Config(sshcfg.Inputs{
		Hosts:       []sshcfg.Host{{Name: "ws", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "ws.local", Port: 22}},
		Patterns:    "UseKeychain",
		IdentityPub: "~/.ssh/ws-auth.pub", IdentityAgent: "~/.ssh/seward.sock",
	})
	if f.SSH.Config != want {
		t.Errorf("ssh_config = %q, want sshcfg's %q", f.SSH.Config, want)
	}
	if got := string(m.Files["/tmp/x/new"]); got != want {
		t.Errorf("ssh checked %q, want the text", got)
	}
}

func TestSSHFactsGiveEachHostItsOwnNode(t *testing.T) {
	m := mac(map[string]string{"ws": values.Text("WS_SLOT", "0"), "lab": values.Text("WS_SLOT", "1")})
	tailnetOf(m, "lab", "ws")
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Match originalhost host.ws exec \"nc -z -G 1 100.64.0.8 22\"", "Match originalhost host.lab exec \"nc -z -G 1 100.64.0.7 22\""} {
		if !strings.Contains(f.SSH.Config, want) {
			t.Errorf("ssh_config lacks %q:\n%s", want, f.SSH.Config)
		}
	}
}

// A VM never runs the app's command line, which gives no answer where no extension is allowed.
func TestSSHFactsReadNoTailnetOnAVM(t *testing.T) {
	m := mac(map[string]string{"ws": values.Text("WS_SLOT", "0")})
	m.Results["sysctl -n kern.hv_vmm_present"] = effecttest.Result{Out: []byte("1\n")}
	tailnetOf(m, "ws")
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || strings.Contains(f.SSH.Config, "Match") || slices.Contains(m.Calls, "run "+statusLine) {
		t.Errorf("read = %q, %v, calls %q; want the fallback alone and no run of the app", f.SSH.Config, err, m.Calls)
	}
}

// With no node, as in CI or before the Mac's login, each host has its fallback alone.
func TestSSHFactsWithNoNodeHoldTheFallbackAlone(t *testing.T) {
	m := mac(map[string]string{"ws": values.Text("WS_SLOT", "0")})
	m.Results[statusLine] = effecttest.Result{Err: errors.New("exit status 1")}
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || strings.Contains(f.SSH.Config, "Match") || !strings.Contains(f.SSH.Config, "HostName ws.local\n") {
		t.Errorf("read = %q, %v; want ws.local and no Match", f.SSH.Config, err)
	}
}

func TestSSHFactsReachACloudVMAtItsRemoteAndPort(t *testing.T) {
	m := mac(map[string]string{"box": values.Text("WS_TARGET", "cloud", "WS_REMOTE", "box.example.com", "WS_REMOTE_SSH_PORT", "2222")})
	f, err := Read(t.Context(), m, env, "/p")
	if want := "Host host.box\n    HostName box.example.com\n    Port 2222\n"; err != nil || !strings.Contains(f.SSH.Config, want) {
		t.Errorf("read = %q, %v; want %q", f.SSH.Config, err, want)
	}
}

func TestSSHFactsRefuseAnOwnHost(t *testing.T) {
	m := mac(map[string]string{"ws": values.Text("WS_SLOT", "0")})
	m.Files["/Users/v/.ssh/config"] = []byte("Host ws\n    User other\n")
	if _, err := Read(t.Context(), m, env, "/p"); err == nil || !strings.Contains(err.Error(), "line 1 of ~/.ssh/config") {
		t.Errorf("read = %v, want the own Host refused", err)
	}
}

func TestSSHFactsRefuseWhatSSHRefuses(t *testing.T) {
	m := mac(map[string]string{"ws": values.Text("WS_SLOT", "0")})
	m.Results["ssh -T -G -F /tmp/x/new host.ws"] = effecttest.Result{Err: errors.New("exit status 255: bad line")}
	if _, err := Read(t.Context(), m, env, "/p"); err == nil || !strings.Contains(err.Error(), "ssh refuses the config") {
		t.Errorf("read = %v, want ssh's refusal", err)
	}
}

func TestGitFactsSignWithSewardsKey(t *testing.T) {
	f, err := Read(t.Context(), mac(nil), env, "/p")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"!/usr/local/bin/gh auth git-credential", "\tsigningkey = \"/Users/v/.ssh/ws-sign.pub\"\n",
		"\tprogram = \"/etc/ws/agent-ssh-keygen\"\n"} {
		if !strings.Contains(f.Git.Config, want) {
			t.Errorf("gitconfig lacks %q:\n%s", want, f.Git.Config)
		}
	}
	if !strings.Contains(f.Git.Keygen, "SSH_AUTH_SOCK='/Users/v/.ssh/seward.sock'") {
		t.Errorf("keygen = %q, want seward's socket", f.Git.Keygen)
	}
}

func TestGitFactsGhFromMise(t *testing.T) {
	m := mac(nil)
	if f, err := Read(t.Context(), m, env, "/p"); err != nil || f.Git.GhFrom != "" {
		t.Errorf("read = %q, %v; want no gh, and no error, where mise has none", f.Git.GhFrom, err)
	}
	gh := "/Users/v/.local/share/mise/installs/gh/2.104.0/gh_2.104.0_macOS_arm64/bin/gh"
	m.Results["mise -C /opt/ws/macos which gh"] = effecttest.Result{Out: []byte(gh + "\n")}
	if f, err := Read(t.Context(), m, env, "/p"); err != nil || f.Git.GhFrom != gh {
		t.Errorf("read = %q, %v; want mise's gh", f.Git.GhFrom, err)
	}
}

func TestSecretsFactsFromMise(t *testing.T) {
	m := mac(nil)
	if f, err := Read(t.Context(), m, env, "/p"); err != nil || f.Secrets != (Secrets{}) {
		t.Errorf("read = %+v, %v; want no tool, and no error, where mise has none", f.Secrets, err)
	}
	fnox := "/Users/v/.local/share/mise/installs/github-jdx-fnox/1.50.0/fnox"
	plugin := "/Users/v/.local/share/mise/installs/age-plugin-yubikey/0.5.1/age-plugin-yubikey"
	m.Results["mise -C /opt/ws/macos which fnox"] = effecttest.Result{Out: []byte(fnox + "\n")}
	m.Results["mise -C /opt/ws/macos which age-plugin-yubikey"] = effecttest.Result{Out: []byte(plugin + "\n")}
	f, err := Read(t.Context(), m, env, "/p")
	if want := (Secrets{FnoxFrom: fnox, PluginFrom: plugin}); err != nil || f.Secrets != want {
		t.Errorf("read = %+v, %v; want mise's %+v", f.Secrets, err, want)
	}
}

func TestSSHFactsSewardFromMise(t *testing.T) {
	m := mac(nil)
	if f, err := Read(t.Context(), m, env, "/p"); err != nil || f.SSH.SewardFrom != "" {
		t.Errorf("read = %q, %v; want no seward, and no error, where mise has none", f.SSH.SewardFrom, err)
	}
	seward := "/Users/v/.local/share/mise/installs/github-zadykian-seward/0.1.0/seward"
	m.Results["mise -C /opt/ws/macos which seward"] = effecttest.Result{Out: []byte(seward + "\n")}
	if f, err := Read(t.Context(), m, env, "/p"); err != nil || f.SSH.SewardFrom != seward {
		t.Errorf("read = %q, %v; want mise's seward", f.SSH.SewardFrom, err)
	}
}

func TestVMFactIsTheHypervisorBit(t *testing.T) {
	for out, want := range map[string]bool{"1\n": true, "0\n": false, "": false} {
		m := mac(nil)
		m.Results["sysctl -n kern.hv_vmm_present"] = effecttest.Result{Out: []byte(out)}
		if f, err := Read(t.Context(), m, env, "/p"); err != nil || f.VM != want {
			t.Errorf("sysctl prints %q: VM = %v, %v; want %v", out, f.VM, err, want)
		}
	}
	if f, err := Read(t.Context(), mac(nil), env, "/p"); err != nil || f.VM {
		t.Errorf("with no sysctl answer: VM = %v, %v; want false and no error", f.VM, err)
	}
}

func TestIkewardFactFromMise(t *testing.T) {
	m := mac(nil)
	if f, err := Read(t.Context(), m, env, "/p"); err != nil || f.Ikeward != (Ikeward{}) {
		t.Errorf("read = %+v, %v; want no tool, and no error, where mise has none", f.Ikeward, err)
	}
	ikeward := "/Users/v/.local/share/mise/installs/github-zadykian-ikeward/0.4.1/ikeward"
	m.Results["mise -C /opt/ws/macos which ikeward"] = effecttest.Result{Out: []byte(ikeward + "\n")}
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || f.Ikeward.From != ikeward {
		t.Errorf("read = %+v, %v; want mise's %s", f.Ikeward, err, ikeward)
	}
}

func TestZshFactFromMise(t *testing.T) {
	m := mac(nil)
	if f, err := Read(t.Context(), m, env, "/p"); err != nil || f.Zsh != (Zsh{}) {
		t.Errorf("read = %+v, %v; want no tool, and no error, where mise has none", f.Zsh, err)
	}
	starship := "/Users/v/.local/share/mise/installs/github-starship-starship/1.28.0/starship"
	m.Results["mise -C /opt/ws/macos which starship"] = effecttest.Result{Out: []byte(starship + "\n")}
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || f.Zsh.StarshipFrom != starship {
		t.Errorf("read = %+v, %v; want mise's %s", f.Zsh, err, starship)
	}
}

// Fresh and the servers that mise installs come from mise. The rest of the servers sit below the
// home whatever mise has.
func TestFreshFactsFromMise(t *testing.T) {
	m := mac(nil)
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || f.Fresh != (Fresh{}) || f.LSP.Gopls != "" || f.LSP.Roslyn != "/Users/v/.dotnet/tools/roslyn-language-server" {
		t.Errorf("read = %+v, %+v, %v; want no Fresh and no gopls, and no error, where mise has none", f.Fresh, f.LSP, err)
	}
	editor := "/Users/v/.local/share/mise/installs/github-sinelaw-fresh/0.5.7/fresh"
	gopls := "/Users/v/.local/share/mise/installs/go-golang-org-x-tools-gopls/0.23.0/bin/gopls"
	m.Results["mise -C /opt/ws/macos which fresh"] = effecttest.Result{Out: []byte(editor + "\n")}
	m.Results["mise -C /opt/ws/macos which gopls"] = effecttest.Result{Out: []byte(gopls + "\n")}
	f, err = Read(t.Context(), m, env, "/p")
	if err != nil || f.Fresh.From != editor || f.LSP.Gopls != gopls {
		t.Errorf("read = %+v, %+v, %v; want mise's Fresh and gopls", f.Fresh, f.LSP, err)
	}
}

func TestReadNeedsTheUser(t *testing.T) {
	if _, err := Read(t.Context(), effecttest.NewMachine(), func(string) string { return "" }, "/p"); err == nil {
		t.Error("read with no USER and HOME = nil, want a refusal")
	}
}
