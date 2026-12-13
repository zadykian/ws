package facts

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The tools' facts are mise's paths of its installs for the tree. A tool that mise lacks leaves its
// fact empty, which fails its own unit alone.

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
	atuin := "/Users/v/.local/share/mise/installs/github-atuinsh-atuin/18.28.0/atuin"
	m.Results["mise -C /opt/ws/macos which starship"] = effecttest.Result{Out: []byte(starship + "\n")}
	m.Results["mise -C /opt/ws/macos which atuin"] = effecttest.Result{Out: []byte(atuin + "\n")}
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || f.Zsh != (Zsh{StarshipFrom: starship, AtuinFrom: atuin}) {
		t.Errorf("read = %+v, %v; want mise's %s and %s", f.Zsh, err, starship, atuin)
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

// delta comes from mise, and the Mac's templates take darwin as their OS.
func TestLazygitFactsFromMise(t *testing.T) {
	m := mac(nil)
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || f.Lazygit != (Lazygit{}) || f.OS() != "darwin" {
		t.Errorf("read = %+v, %q, %v; want no delta and no error, where mise has none, on darwin", f.Lazygit, f.OS(), err)
	}
	delta := "/Users/v/.local/share/mise/installs/github-dandavison-delta/0.23.0/delta"
	m.Results["mise -C /opt/ws/macos which delta"] = effecttest.Result{Out: []byte(delta + "\n")}
	f, err = Read(t.Context(), m, env, "/p")
	if err != nil || f.Lazygit.DeltaFrom != delta {
		t.Errorf("read = %+v, %v; want mise's delta", f.Lazygit, err)
	}
}
