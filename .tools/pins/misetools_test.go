package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// miseTree copies the roles' mise files with [tools] and links each side's conf.d, as the tree does.
func miseTree(t *testing.T) string {
	t.Helper()
	root := copyTree(t, "ubuntu/roles/devtools/mise.guest.toml", "ubuntu/roles/secrets/mise.host.toml",
		"macos/roles/secrets/mise.macos.toml", "ubuntu/guest/mise/mise.guest.lock")
	for dir, to := range map[string]string{"ubuntu/guest/mise": "../../roles", "ubuntu/host/mise": "../../roles", "macos/mise": "../roles"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, filepath.Join(root, dir, "conf.d")); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func outdatedJSON(entries ...string) string {
	return "{" + strings.Join(entries, ",") + "}"
}

func entry(name, requested, bump, source string) string {
	if bump != "null" {
		bump = `"` + bump + `"`
	}
	return `"` + name + `": {"name": "` + name + `", "requested": "` + requested + `", "current": null, "bump": ` + bump +
		`, "latest": "9", "source": {"type": "mise.toml", "path": "` + source + `"}}`
}

func TestMiseToolsBumpsTheRolesFilesAndLocksTheSidesThatMoved(t *testing.T) {
	root := miseTree(t)
	guest := filepath.Join(root, "ubuntu/guest/mise/conf.d/devtools/mise.guest.toml")
	mac := filepath.Join(root, "macos/mise/conf.d/secrets/mise.macos.toml")
	bin, log := fakeMise(t, map[string]string{
		"guest": outdatedJSON(
			entry("go", "1.27.3", "1.28.0", guest),
			entry("go:golang.org/x/tools/gopls", "0.23.0", "0.24.1", guest),
			entry("go:github.com/go-delve/delve/cmd/dlv", "1.27.2", "null", guest),
			entry("github:docker/docker-language-server", "0.20.1", "0.21.0", guest),
			entry("github:supabase-community/postgres-language-server", "0.28.2", "0.28.2", guest)),
		"host":  outdatedJSON(entry("github:jdx/fnox", "1.50.0", "null", filepath.Join(root, "ubuntu/host/mise/conf.d/secrets/mise.host.toml"))),
		"macos": outdatedJSON(entry("github:jdx/fnox", "1.50.0", "1.51.0", mac)),
	})
	before := readFile(t, filepath.Join(root, "ubuntu/roles/secrets/mise.host.toml"))
	tr := &tree{root: root, gh: newGitHub("http://127.0.0.1:1", "fake-token"), miseBin: bin}
	if err := tr.miseTools(context.Background()); err != nil {
		t.Fatal(err)
	}
	devtools := readFile(t, filepath.Join(root, "ubuntu/roles/devtools/mise.guest.toml"))
	for _, want := range []string{
		"\ngo = \"1.28.0\"\n",
		"\n\"go:golang.org/x/tools/gopls\" = \"0.24.1\"\n",
		"\n\"go:github.com/go-delve/delve/cmd/dlv\" = \"1.27.2\"\n",
		"[tools.\"github:docker/docker-language-server\"]\nversion = \"0.21.0\"\n",
		"[tools.\"github:supabase-community/postgres-language-server\"]\nversion = \"0.28.2\"\n",
	} {
		if !strings.Contains(devtools, want) {
			t.Errorf("devtools' file lacks %q:\n%s", want, devtools)
		}
	}
	if !strings.Contains(readFile(t, filepath.Join(root, "macos/roles/secrets/mise.macos.toml")), "\n\"github:jdx/fnox\" = \"1.51.0\"\n") {
		t.Error("the Mac's fnox stayed")
	}
	if readFile(t, filepath.Join(root, "ubuntu/roles/secrets/mise.host.toml")) != before {
		t.Error("the host's file changed with no bump")
	}
	wantMoves := []move{
		{"guest:github:docker/docker-language-server", "0.20.1", "0.21.0"},
		{"guest:go", "1.27.3", "1.28.0"},
		{"guest:go:golang.org/x/tools/gopls", "0.23.0", "0.24.1"},
		{"macos:github:jdx/fnox", "1.50.0", "1.51.0"},
	}
	if !slices.Equal(tr.r.moves, wantMoves) {
		t.Errorf("moves %v; want %v", tr.r.moves, wantMoves)
	}
	runs := strings.Split(strings.TrimSuffix(readFile(t, log), "\n"), "\n")
	var calls []string
	names := "GITHUB_TOKEN HOME MISE_CACHE_DIR MISE_CONFIG_DIR MISE_DATA_DIR MISE_ENV MISE_STATE_DIR MISE_TRUSTED_CONFIG_PATHS PATH "
	for _, run := range runs {
		f := strings.Split(run, "|")
		calls = append(calls, f[0]+" "+strings.Replace(f[1], root, "ROOT", 1)+" "+f[2])
		want := names
		if f[2] != "" {
			want = strings.Replace(names, "MISE_ENV ", "MISE_ENV MISE_LOCKED ", 1)
		}
		if got := f[3]; got != want {
			t.Errorf("mise ran with the variables %q; want %q", got, want)
		}
	}
	wantCalls := []string{
		"host -C ROOT/ubuntu/host outdated --bump --json ",
		"guest -C ROOT/ubuntu/guest outdated --bump --json ",
		"guest -C ROOT/ubuntu/guest lock --platform linux-x64,linux-arm64 0",
		"macos -C ROOT/macos outdated --bump --json ",
		"macos -C ROOT/macos lock --platform macos-arm64 0",
	}
	if !slices.Equal(calls, wantCalls) {
		t.Errorf("mise's runs %q; want %q", calls, wantCalls)
	}
}

func TestMiseToolsFailsOnAPinOutsideTheRoles(t *testing.T) {
	root := miseTree(t)
	frame := filepath.Join(root, "ubuntu/guest/mise/mise.toml")
	if err := os.WriteFile(frame, []byte("[tools]\ngo = \"1.27.3\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin, _ := fakeMise(t, map[string]string{"guest": outdatedJSON(entry("go", "1.27.3", "1.28.0", frame))})
	err := (&tree{root: root, gh: newGitHub("http://127.0.0.1:1", ""), miseBin: bin}).miseTools(context.Background())
	if err == nil || !strings.Contains(err.Error(), "guest:go is pinned in "+frame+", which is no role's mise.guest.toml") {
		t.Errorf("miseTools: %v; want the file refused", err)
	}
	if readFile(t, frame) != "[tools]\ngo = \"1.27.3\"\n" {
		t.Error("the refused file changed")
	}
}
