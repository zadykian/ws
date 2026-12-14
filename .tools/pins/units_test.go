package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// unitSpecFiles are the specs that pin a download today, which main_test.go's run copies.
var unitSpecFiles = []string{
	"ubuntu/roles/ikeward/units.toml.tmpl",
	"ubuntu/roles/otelcol/units.toml.tmpl",
	"ubuntu/roles/registry/units.toml.tmpl",
	"ubuntu/roles/fans/units.toml.tmpl",
	"ubuntu/roles/devtools/units.toml.tmpl",
	"macos/roles/dotnet/units.toml.tmpl",
}

// The specs of a fake tree, one of each form that make pins reads. A release's binary, a package
// with one digest, and a tree at its latest come from GitHub's releases. A commit's tarball and
// another host's archives come from no release.
const (
	binarySpec = "[binary.a]\nversion = \"1.0.0\"\nurl = \"https://github.com/o/a/releases/download/v{version}/a-linux-{arch}\"\n" +
		"sha256 = { amd64 = \"" + zeros + "\", arm64 = \"" + ones + "\" }\npath = \"/usr/local/bin/a\"\n"
	debSpec = "# b's package.\n[deb.b]\nversion = \"1.0.0\"\nurl = \"https://github.com/o/b/releases/download/v{version}/b_{version}_linux_{arch}.deb\"\n" +
		"sha256 = { amd64 = \"" + zeros + "\", arm64 = \"" + ones + "\" }\n"
	treeSpec = "[tree.c]\npath = \"/usr/local/lib/c\"\n\n[[tree.c.archive]]\nversion = \"1.0.0\"\n" +
		"url = \"https://github.com/o/c/releases/download/v{version}/c_{version}_linux_{arch}.tar.gz\"\n" +
		"sha256 = { amd64 = \"" + zeros + "\", arm64 = \"" + ones + "\" }\n"
	commitSpec = "[dkms.d]\nversion = \"0a1b2c3d\"\nurl = \"https://github.com/o/d/archive/0a1b2c3d.tar.gz\"\nsha256 = \"" + zeros + "\"\n"
	hostSpec   = "[tree.e]\npath = \"/opt/e\"\n\n[[tree.e.archive]]\nversion = \"1.0.0\"\n" +
		"url = \"https://example.com/e/{version}/e-{arch}.tar.gz\"\nsha256 = { arm64 = \"" + zeros + "\" }\n\n" +
		"[[tree.e.archive]]\nversion = \"2.0.0\"\nurl = \"https://example.com/e/{version}/e-{arch}.tar.gz\"\nsha256 = { arm64 = \"" + ones + "\" }\n"
	zeros = "0000000000000000000000000000000000000000000000000000000000000000"
	ones  = "1111111111111111111111111111111111111111111111111111111111111111"
)

// fakeSpecs are the fake tree's specs by their paths from the root.
var fakeSpecs = map[string]string{
	"ubuntu/roles/a/units.toml.tmpl": binarySpec,
	"ubuntu/roles/b/units.toml.tmpl": debSpec,
	"ubuntu/roles/c/units.toml.tmpl": treeSpec,
	"ubuntu/roles/d/units.toml.tmpl": commitSpec,
	"macos/roles/e/units.toml.tmpl":  hostSpec,
}

func TestUnitsBumpsEachReleaseToItsLatest(t *testing.T) {
	root := writeTree(t, fakeSpecs)
	f := newFakeGitHub(t, map[string]fakeRelease{
		"o/a": {tag: "v2.0.0", files: map[string]string{"a-linux-amd64": "a", "a-linux-arm64": "b"}},
		"o/b": {tag: "v2.0.0", files: map[string]string{"b_2.0.0_linux_amd64.deb": "c", "b_2.0.0_linux_arm64.deb": "d"},
			noDigest: map[string]bool{"b_2.0.0_linux_arm64.deb": true}},
		// c's latest is its pin, so it stays.
		"o/c": {tag: "v1.0.0"},
	})
	tr := &tree{root: root, gh: f.client()}
	if err := tr.units(context.Background()); err != nil {
		t.Fatal(err)
	}
	bumped := strings.NewReplacer("\"1.0.0\"", "\"2.0.0\"", zeros, sumOf("a"), ones, sumOf("b"))
	if got, want := readFile(t, filepath.Join(root, "ubuntu/roles/a/units.toml.tmpl")), bumped.Replace(binarySpec); got != want {
		t.Errorf("a's spec:\n%s\nwant:\n%s", got, want)
	}
	bumped = strings.NewReplacer("\"1.0.0\"", "\"2.0.0\"", zeros, sumOf("c"), ones, sumOf("d"))
	if got, want := readFile(t, filepath.Join(root, "ubuntu/roles/b/units.toml.tmpl")), bumped.Replace(debSpec); got != want {
		t.Errorf("b's spec:\n%s\nwant:\n%s", got, want)
	}
	for _, file := range []string{"ubuntu/roles/c/units.toml.tmpl", "ubuntu/roles/d/units.toml.tmpl", "macos/roles/e/units.toml.tmpl"} {
		if readFile(t, filepath.Join(root, file)) != fakeSpecs[file] {
			t.Errorf("%s changed; want it byte-equal", file)
		}
	}
	wantMoves := []move{{"a/binary.a", "1.0.0", "2.0.0"}, {"b/deb.b", "1.0.0", "2.0.0"}}
	if !slices.Equal(tr.r.moves, wantMoves) {
		t.Errorf("moves %v; want %v", tr.r.moves, wantMoves)
	}
	var unchecked []string
	for _, p := range tr.r.unchecked {
		unchecked = append(unchecked, p.id+" "+p.where)
	}
	want := []string{
		"d/dkms.d ubuntu/roles/d/units.toml.tmpl:3",
		"e/tree.e macos/roles/e/units.toml.tmpl:6",
		"e/tree.e macos/roles/e/units.toml.tmpl:11",
	}
	if !slices.Equal(unchecked, want) {
		t.Errorf("unchecked %q; want %q", unchecked, want)
	}
}

func TestUnitsSpellsTheArchitecturesAsTheTreeDoes(t *testing.T) {
	root := t.TempDir()
	spec := "[tree.x]\npath = \"/opt/x\"\narch_names = { amd64 = \"x64\" }\n\n[[tree.x.archive]]\nversion = \"1.0.0\"\n" +
		"url = \"https://github.com/o/x/releases/download/{version}/x-{version}-{arch}.tgz\"\n" +
		"sha256 = { amd64 = \"" + strings.Repeat("0", 64) + "\", arm64 = \"" + strings.Repeat("1", 64) + "\" }\n"
	file := filepath.Join(root, "ubuntu/roles/x/units.toml.tmpl")
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(spec), 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFakeGitHub(t, map[string]fakeRelease{"o/x": {tag: "2.0.0", files: map[string]string{"x-2.0.0-x64.tgz": "a", "x-2.0.0-arm64.tgz": "b"}}})
	tr := &tree{root: root, gh: f.client()}
	if err := tr.units(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("1.0.0", "2.0.0", strings.Repeat("0", 64), sumOf("a"), strings.Repeat("1", 64), sumOf("b")).Replace(spec)
	if got := readFile(t, file); got != want {
		t.Errorf("the spec:\n%s\nwant:\n%s", got, want)
	}
}

func TestUnitsLeavesALatestOlderThanItsPin(t *testing.T) {
	root := writeTree(t, map[string]string{"ubuntu/roles/a/units.toml.tmpl": binarySpec})
	f := newFakeGitHub(t, map[string]fakeRelease{"o/a": {tag: "v0.9.0", files: map[string]string{
		"a-linux-amd64": "a", "a-linux-arm64": "b",
	}}})
	tr := &tree{root: root, gh: f.client()}
	if err := tr.units(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(root, "ubuntu/roles/a/units.toml.tmpl")) != binarySpec || len(tr.r.moves) != 0 {
		t.Errorf("moves %v, or the spec changed; want a left at its pin", tr.r.moves)
	}
	if len(tr.r.notes) != 1 || !strings.HasPrefix(tr.r.notes[0], "a/binary.a: GitHub's latest release, 0.9.0, is older than the pin 1.0.0") {
		t.Errorf("notes %q; want a's", tr.r.notes)
	}
}

func TestUnitsFailsOnAMissingFile(t *testing.T) {
	root := writeTree(t, map[string]string{"ubuntu/roles/a/units.toml.tmpl": binarySpec})
	f := newFakeGitHub(t, map[string]fakeRelease{"o/a": {tag: "v2.0.0", files: map[string]string{"a-linux-amd64": "a"}}})
	err := (&tree{root: root, gh: f.client()}).units(context.Background())
	if err == nil || !strings.Contains(err.Error(), "a/binary.a: release v2.0.0 of o/a has no file a-linux-arm64") {
		t.Errorf("units: %v; want the missing file named", err)
	}
}

func TestTreesUnitPinsAreFound(t *testing.T) {
	var release, held, other []string
	for _, glob := range unitSpecs {
		files, err := filepath.Glob(filepath.Join(realRoot, glob))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			lines := strings.Split(readFile(t, file), "\n")
			for _, p := range scanSpec(filepath.Base(filepath.Dir(file)), file, lines) {
				_, _, _, ok := p.release()
				_, isHeld := holds[p.id]
				switch {
				case isHeld:
					held = append(held, p.id)
				case ok:
					release = append(release, p.id)
				default:
					other = append(other, p.id)
				}
			}
		}
	}
	if want := []string{"caddy/deb.caddy", "ikeward/binary.ikeward", "otelcol/deb.otelcol", "registry/tree.registry"}; !slices.Equal(release, want) {
		t.Errorf("release pins %v; want %v", release, want)
	}
	if len(held) != 0 {
		t.Errorf("held %v; want none", held)
	}
	if want := []string{"devtools/tree.devtools-dotnet", "fans/dkms.fans", "dotnet/tree.dotnet"}; !slices.Equal(other, want) {
		t.Errorf("unchecked %v; want %v", other, want)
	}
}
