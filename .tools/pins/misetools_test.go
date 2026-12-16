package main

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// miseFiles are the mise files of a fake tree, with fake tools and versions. Each side has a
// role's file, and a role of each side links the shared file as its plain mise.toml.
var miseFiles = map[string]string{
	"ubuntu/roles/dev/mise.guest.toml": "[tools]\nc = \"1.0.0\"\n\"github:example/a\" = \"1.0.0\" # a\n" +
		"\"go:example.com/b\" = \"1.0.0\"\n\n[tools.\"github:example/d\"]\nversion = \"1.0.0\"\nbin = \"d\"\n",
	"ubuntu/roles/keys/mise.host.toml":  "[tools]\n\"github:example/e\" = \"1.0.0\"\n",
	"macos/roles/keys/mise.macos.toml":  "[tools]\n\"github:example/e\" = \"1.0.0\"\n",
	"internal/shared/tools.toml":        "[tools]\n\"github:example/s\" = \"1.0.0\"\n",
	"ubuntu/guest/mise/mise.guest.lock": "# a lock\n",
}

// miseLinks are the fake tree's links: each side's conf.d to its roles, as the tree has them, and
// the roles' plain mise.toml to the shared file.
var miseLinks = map[string]string{
	"ubuntu/guest/mise/conf.d":      "../../roles",
	"ubuntu/host/mise/conf.d":       "../../roles",
	"macos/mise/conf.d":             "../roles",
	"ubuntu/roles/shared/mise.toml": "../../../internal/shared/tools.toml",
	"macos/roles/shared/mise.toml":  "../../../internal/shared/tools.toml",
}

// writeMiseTree writes the files and links into a temp root, and returns the root.
func writeMiseTree(t *testing.T, files, links map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, to := range links {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// miseTree writes the fake tree, with extra files and links beside its own.
func miseTree(t *testing.T, files, links map[string]string) string {
	t.Helper()
	return writeMiseTree(t, merged(miseFiles, files), merged(miseLinks, links))
}

func merged(a, b map[string]string) map[string]string {
	m := maps.Clone(a)
	maps.Copy(m, b)
	return m
}

func outdatedJSON(entries ...string) string {
	return "{" + strings.Join(entries, ",") + "}"
}

// entry is a tool that mise reports pinned at 1.0.0 in source, with its bump or null.
func entry(name, bump, source string) string {
	if bump != "null" {
		bump = `"` + bump + `"`
	}
	return `"` + name + `": {"name": "` + name + `", "requested": "1.0.0", "current": null, "bump": ` + bump +
		`, "latest": "9.0.0", "source": {"type": "mise.toml", "path": "` + source + `"}}`
}

// sideFile is a role's file as the side's mise loads it, through the side's conf.d.
func sideFile(root, side, file string) string {
	if side == "macos" {
		return filepath.Join(root, "macos/mise/conf.d", file)
	}
	return filepath.Join(root, "ubuntu", side, "mise/conf.d", file)
}

// miseCalls returns mise's runs that the log holds, with the root as ROOT, and fails the test on
// a run whose environment holds other names than its own.
func miseCalls(t *testing.T, log, root string) []string {
	t.Helper()
	var calls []string
	names := "GITHUB_TOKEN HOME MISE_CACHE_DIR MISE_CONFIG_DIR MISE_DATA_DIR MISE_ENV MISE_STATE_DIR MISE_TRUSTED_CONFIG_PATHS PATH "
	for _, run := range strings.Split(strings.TrimSuffix(readFile(t, log), "\n"), "\n") {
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
	return calls
}

// wantOutdated are the runs of mise outdated, one a side, that every run of miseTools makes first.
var wantOutdated = []string{
	"host -C ROOT/ubuntu/host outdated --bump --json ",
	"guest -C ROOT/ubuntu/guest outdated --bump --json ",
	"macos -C ROOT/macos outdated --bump --json ",
}

// sameFiles fails the test on a file of the fake tree whose text is not want's, or the tree's own
// where want lacks it. It fails a link of the tree that a write turned into a file too.
func sameFiles(t *testing.T, root string, want map[string]string) {
	t.Helper()
	for name, text := range merged(miseFiles, want) {
		if got := readFile(t, filepath.Join(root, name)); got != text {
			t.Errorf("%s holds\n%s\nwant\n%s", name, got, text)
		}
	}
	for name := range miseLinks {
		if fi, err := os.Lstat(filepath.Join(root, name)); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s is no link: %v", name, err)
		}
	}
}

func TestMiseToolsBumpsTheRolesFilesAndLocksTheSidesThatMoved(t *testing.T) {
	t.Parallel()
	root := miseTree(t, nil, nil)
	guest := sideFile(root, "guest", "dev/mise.guest.toml")
	shared := func(side string) string { return sideFile(root, side, "shared/mise.toml") }
	bin, log := fakeMise(t, map[string]string{
		"guest": outdatedJSON(
			entry("c", "1.0.0", guest),
			entry("github:example/a", "1.1.0", guest),
			entry("go:example.com/b", "null", guest),
			entry("github:example/d", "2.0.0", guest),
			entry("github:example/s", "1.2.0", shared("guest"))),
		"host": outdatedJSON(
			entry("github:example/e", "null", sideFile(root, "host", "keys/mise.host.toml")),
			entry("github:example/s", "1.2.0", shared("host"))),
		"macos": outdatedJSON(
			entry("github:example/e", "1.1.0", sideFile(root, "macos", "keys/mise.macos.toml")),
			entry("github:example/s", "1.2.0", shared("macos"))),
	})
	tr := &tree{root: root, gh: newGitHub("http://127.0.0.1:1", "fake-token"), miseBin: bin}
	if err := tr.miseTools(context.Background()); err != nil {
		t.Fatal(err)
	}
	sameFiles(t, root, map[string]string{
		"ubuntu/roles/dev/mise.guest.toml": "[tools]\nc = \"1.0.0\"\n\"github:example/a\" = \"1.1.0\" # a\n" +
			"\"go:example.com/b\" = \"1.0.0\"\n\n[tools.\"github:example/d\"]\nversion = \"2.0.0\"\nbin = \"d\"\n",
		"macos/roles/keys/mise.macos.toml": "[tools]\n\"github:example/e\" = \"1.1.0\"\n",
		"internal/shared/tools.toml":       "[tools]\n\"github:example/s\" = \"1.2.0\"\n",
	})
	wantMoves := []move{
		{"host:github:example/s", "1.0.0", "1.2.0"},
		{"guest:github:example/s", "1.0.0", "1.2.0"},
		{"macos:github:example/s", "1.0.0", "1.2.0"},
		{"guest:github:example/a", "1.0.0", "1.1.0"},
		{"guest:github:example/d", "1.0.0", "2.0.0"},
		{"macos:github:example/e", "1.0.0", "1.1.0"},
	}
	if !slices.Equal(tr.r.moves, wantMoves) {
		t.Errorf("moves %v; want %v", tr.r.moves, wantMoves)
	}
	wantCalls := append(slices.Clone(wantOutdated),
		"host -C ROOT/ubuntu/host lock --platform linux-x64,linux-arm64 0",
		"guest -C ROOT/ubuntu/guest lock --platform linux-x64,linux-arm64 0",
		"macos -C ROOT/macos lock --platform macos-arm64 0")
	if calls := miseCalls(t, log, root); !slices.Equal(calls, wantCalls) {
		t.Errorf("mise's runs %q; want %q", calls, wantCalls)
	}
}

// TestMiseToolsLocksASideThatMovedAlone holds a side whose role's file moved, with the other
// sides at their newest: it alone locks.
func TestMiseToolsLocksASideThatMovedAlone(t *testing.T) {
	t.Parallel()
	root := miseTree(t, nil, nil)
	bin, log := fakeMise(t, map[string]string{
		"host":  outdatedJSON(entry("github:example/e", "1.1.0", sideFile(root, "host", "keys/mise.host.toml"))),
		"macos": outdatedJSON(entry("github:example/s", "null", sideFile(root, "macos", "shared/mise.toml"))),
	})
	if err := (&tree{root: root, gh: newGitHub("http://127.0.0.1:1", "fake-token"), miseBin: bin}).miseTools(context.Background()); err != nil {
		t.Fatal(err)
	}
	sameFiles(t, root, map[string]string{"ubuntu/roles/keys/mise.host.toml": "[tools]\n\"github:example/e\" = \"1.1.0\"\n"})
	wantCalls := append(slices.Clone(wantOutdated), "host -C ROOT/ubuntu/host lock --platform linux-x64,linux-arm64 0")
	if calls := miseCalls(t, log, root); !slices.Equal(calls, wantCalls) {
		t.Errorf("mise's runs %q; want %q", calls, wantCalls)
	}
}

// TestMiseToolsFailsOnTwoNewestOfASharedPin holds a shared file that the sides find two newest
// versions for: the run fails before it writes a file or locks a side.
func TestMiseToolsFailsOnTwoNewestOfASharedPin(t *testing.T) {
	t.Parallel()
	root := miseTree(t, nil, nil)
	bin, log := fakeMise(t, map[string]string{
		"guest": outdatedJSON(
			entry("github:example/a", "1.1.0", sideFile(root, "guest", "dev/mise.guest.toml")),
			entry("github:example/s", "1.2.0", sideFile(root, "guest", "shared/mise.toml"))),
		"macos": outdatedJSON(entry("github:example/s", "1.3.0", sideFile(root, "macos", "shared/mise.toml"))),
	})
	err := (&tree{root: root, gh: newGitHub("http://127.0.0.1:1", "fake-token"), miseBin: bin}).miseTools(context.Background())
	if want := "guest:github:example/s finds 1.2.0 the newest and macos:github:example/s finds 1.3.0"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("miseTools: %v; want %q", err, want)
	}
	sameFiles(t, root, nil)
	if calls := miseCalls(t, log, root); !slices.Equal(calls, wantOutdated) {
		t.Errorf("mise's runs %q; want outdated alone", calls)
	}
}

// TestMiseToolsLeavesASharedPinThatASideHolds holds a hold of one side, which leaves the file that
// the other sides share with it.
func TestMiseToolsLeavesASharedPinThatASideHolds(t *testing.T) { //nolint:paralleltest // it sets holds, which other tests read
	holds["macos:github:example/s"] = "a test's hold"
	t.Cleanup(func() { delete(holds, "macos:github:example/s") })
	root := miseTree(t, nil, nil)
	bin, log := fakeMise(t, map[string]string{
		"guest": outdatedJSON(entry("github:example/s", "1.2.0", sideFile(root, "guest", "shared/mise.toml"))),
		"macos": outdatedJSON(entry("github:example/s", "1.2.0", sideFile(root, "macos", "shared/mise.toml"))),
	})
	tr := &tree{root: root, gh: newGitHub("http://127.0.0.1:1", "fake-token"), miseBin: bin}
	if err := tr.miseTools(context.Background()); err != nil {
		t.Fatal(err)
	}
	sameFiles(t, root, nil)
	if len(tr.r.moves) != 0 {
		t.Errorf("moves %v; want none", tr.r.moves)
	}
	if calls := miseCalls(t, log, root); !slices.Equal(calls, wantOutdated) {
		t.Errorf("mise's runs %q; want outdated alone", calls)
	}
}

func TestMiseToolsFailsOnAPinOutsideTheRoles(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name         string
		files, links map[string]string
		// source is the file that mise reports, from the root, and err the error's end.
		source, err string
	}{
		{
			name:   "the side's frame",
			files:  map[string]string{"ubuntu/guest/mise/mise.toml": "[tools]\n\"github:example/f\" = \"1.0.0\"\n"},
			source: "ubuntu/guest/mise/mise.toml",
			err:    "ubuntu/guest/mise/mise.toml, which is no role's mise.toml or mise.guest.toml of the tree",
		},
		{
			name:   "another side's file",
			files:  map[string]string{"ubuntu/roles/odd/mise.host.toml": "[tools]\n\"github:example/f\" = \"1.0.0\"\n"},
			source: "ubuntu/guest/mise/conf.d/odd/mise.host.toml",
			err:    "conf.d/odd/mise.host.toml, which is no role's mise.toml or mise.guest.toml of the tree",
		},
		{
			name:   "a link outside internal",
			files:  map[string]string{"other/tools.toml": "[tools]\n\"github:example/f\" = \"1.0.0\"\n"},
			links:  map[string]string{"ubuntu/roles/odd/mise.toml": "../../../other/tools.toml"},
			source: "ubuntu/guest/mise/conf.d/odd/mise.toml",
			err:    "ubuntu/roles/odd/mise.toml, which links to other/tools.toml: a role's mise.toml may link to internal/PKG/tools.toml alone",
		},
		{
			name:   "a side's file that links to internal",
			files:  map[string]string{"internal/odd/tools.toml": "[tools]\n\"github:example/f\" = \"1.0.0\"\n"},
			links:  map[string]string{"ubuntu/roles/odd/mise.guest.toml": "../../../internal/odd/tools.toml"},
			source: "ubuntu/guest/mise/conf.d/odd/mise.guest.toml",
			err:    "ubuntu/roles/odd/mise.guest.toml, which links to internal/odd/tools.toml: a role's mise.toml may link to internal/PKG/tools.toml alone",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := miseTree(t, c.files, c.links)
			bin, log := fakeMise(t, map[string]string{"guest": outdatedJSON(entry("github:example/f", "1.1.0", filepath.Join(root, c.source)))})
			err := (&tree{root: root, gh: newGitHub("http://127.0.0.1:1", "fake-token"), miseBin: bin}).miseTools(context.Background())
			if err == nil || !strings.HasPrefix(err.Error(), "guest:github:example/f is pinned in ") || !strings.HasSuffix(err.Error(), c.err) {
				t.Errorf("miseTools: %v; want the file refused, ending %q", err, c.err)
			}
			for name, text := range c.files {
				if readFile(t, filepath.Join(root, name)) != text {
					t.Errorf("the refused %s changed", name)
				}
			}
			if calls := miseCalls(t, log, root); !slices.Equal(calls, wantOutdated) {
				t.Errorf("mise's runs %q; want outdated alone", calls)
			}
		})
	}
}
