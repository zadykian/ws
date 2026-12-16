package secrets_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

func TestCheckHostname(t *testing.T) {
	t.Parallel()
	for _, h := range []string{"ws", "ws-a1", "1", strings.Repeat("a", 63)} {
		if err := secrets.CheckHostname(h); err != nil {
			t.Errorf("CheckHostname(%q) gives %v", h, err)
		}
	}
	for _, h := range []string{"nano", "backup", "fleet", "local", "default", "Ws", "ws.lan", "-ws", "ws-", "ws_a", "", strings.Repeat("a", 64)} {
		if err := secrets.CheckHostname(h); err == nil || !strings.Contains(err.Error(), "set a hostname of one label at ws") {
			t.Errorf("CheckHostname(%q) gives %v, want the hint", h, err)
		}
	}
}

func TestHasSecrets(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"root = true\n": false,
		"[secrets]\n":   false,
		"[secrets]\nA= { provider = \"age\", value = \"YWdl\" }\n": true,
	} {
		if has, err := secrets.HasSecrets([]byte(text)); has != want || err != nil {
			t.Errorf("HasSecrets(%q) gives %v, %v, want %v", text, has, err, want)
		}
	}
}

func TestReadFilesSkipsTheLocalFile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs[cloneDir] = 0o755
	for _, name := range []string{"fnox.toml", "fnox.ws-a.toml", "fnox.local.toml", "README.md", "fnox.toml.orig"} {
		m.Files[cloneDir+"/"+name] = []byte(name)
	}
	f, err := secrets.ReadFiles(m, cloneDir)
	if err != nil {
		t.Fatal(err)
	}
	if names := slices.Sorted(maps.Keys(f)); !slices.Equal(names, []string{"fnox.toml", "fnox.ws-a.toml"}) || string(f["fnox.toml"]) != "fnox.toml" {
		t.Errorf("ReadFiles reads %q, want fnox.toml and fnox.ws-a.toml", names)
	}
}

func TestWriteFilesWritesTheNamedFiles(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	f := secrets.Files{"fnox.toml": []byte("a"), "fnox.ws-a.toml": []byte("b")}
	if err := secrets.WriteFiles(t.Context(), m, cloneDir, f, []string{"fnox.ws-a.toml"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Calls, []string{"write " + cloneDir + "/fnox.ws-a.toml 644"}) || string(m.Files[cloneDir+"/fnox.ws-a.toml"]) != "b" {
		t.Errorf("WriteFiles ran %q", m.Calls)
	}
	// A file that f lacks is one that the edit removed, as a guest's profile.
	gone := "rm -f -- " + cloneDir + "/fnox.ws-b.toml"
	m.Results[gone] = effecttest.Result{}
	if err := secrets.WriteFiles(t.Context(), m, cloneDir, f, []string{"fnox.ws-b.toml"}); err != nil ||
		!slices.Contains(m.Calls, "run "+gone) {
		t.Errorf("WriteFiles of a file it lacks gives %v, calls %q; want it removed", err, m.Calls)
	}
	// A file that no profile owns is never removed: the caller listed it by mistake.
	shared := "rm -f -- " + cloneDir + "/fnox.toml"
	m.Results[shared] = effecttest.Result{}
	if err := secrets.WriteFiles(t.Context(), m, cloneDir, secrets.Files{}, []string{"fnox.toml"}); err == nil ||
		slices.Contains(m.Calls, "run "+shared) {
		t.Errorf("WriteFiles of fnox.toml, which it lacks, gives %v, calls %q; want an error and no removal", err, m.Calls)
	}
}

func TestReencryptRunsFnoxUnderTheProviderOfEachFileThatHoldsAValue(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const value = "[secrets]\nA = { provider = \"age\", value = \"YWdl\" }\n"
	mac := secretstest.New(effecttest.NewMachine(), map[string]string{})
	repo, err := secrets.RepoOf(mac, secrets.Tree)
	if err != nil {
		t.Fatal(err)
	}
	c, err := secrets.Open(ctx, mac, repo)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	f := secrets.Files{secrets.SharedFile: []byte(value), secrets.ProfileFile("ws-a"): []byte(value),
		secrets.ProfileFile("ws-b"): []byte("[secrets]\n")}
	if err := secrets.Reencrypt(ctx, c, f, []string{secrets.SharedFile, secrets.ProfileFile("ws-a"),
		secrets.ProfileFile("ws-b")}); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"reencrypt", "-p", secrets.SharedProvider, "-f"},
		{"-P", "ws-a", "reencrypt", "-p", secrets.ProfileProvider, "-f"}}
	if got := mac.Fnoxed(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Reencrypt ran fnox %q, want %q: ws-b's file holds no value", got, want)
	}
}
