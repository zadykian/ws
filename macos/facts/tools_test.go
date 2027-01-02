package facts

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A tool's path is that of mise's install for the tree. A tool that mise lacks has an empty one,
// and no error, so that a fresh Mac still plans.
func TestToolPathFromMise(t *testing.T) {
	t.Parallel()
	m := mac(nil)
	gh := "/Users/v/.local/share/mise/installs/gh/VERSION/gh_VERSION_macOS_arm64/bin/gh"
	m.Results["/usr/local/bin/mise -C /opt/ws/macos which gh"] = effecttest.Result{Out: []byte(gh + "\n")}
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"gh": gh, "fnox": ""} {
		if got := f.ToolPath(name); got != want {
			t.Errorf("the path of %s = %q, want %q", name, got, want)
		}
	}
}

// The servers that mise installs come from mise. The rest sit below the home whatever mise has.
func TestServersFromMise(t *testing.T) {
	t.Parallel()
	m := mac(nil)
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || f.LSP.Gopls != "" || f.LSP.Roslyn != "/Users/v/.dotnet/tools/roslyn-language-server" {
		t.Errorf("read = %+v, %v; want no gopls, and no error, where mise has none", f.LSP, err)
	}
	gopls := "/Users/v/.local/share/mise/installs/go-golang-org-x-tools-gopls/VERSION/bin/gopls"
	m.Results["/usr/local/bin/mise -C /opt/ws/macos which gopls"] = effecttest.Result{Out: []byte(gopls + "\n")}
	if f, err = Read(t.Context(), m, env, "/p"); err != nil || f.LSP.Gopls != gopls {
		t.Errorf("read = %+v, %v; want mise's gopls", f.LSP, err)
	}
}

// A template that both sides share takes darwin as the Mac's OS.
func TestTheMacsOS(t *testing.T) {
	t.Parallel()
	if got := (Mac{}).OS(); got != "darwin" {
		t.Errorf("OS = %q, want darwin", got)
	}
}
