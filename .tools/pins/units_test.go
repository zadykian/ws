package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// unitSpecFiles are the specs that pin a download today.
var unitSpecFiles = []string{
	"ubuntu/roles/ikeward/units.toml.tmpl",
	"ubuntu/roles/otelcol/units.toml.tmpl",
	"ubuntu/roles/registry/units.toml.tmpl",
	"ubuntu/roles/fresh/units.toml.tmpl",
	"ubuntu/roles/fans/units.toml.tmpl",
	"ubuntu/roles/devtools/units.toml.tmpl",
	"macos/roles/dotnet/units.toml.tmpl",
}

func TestUnitsBumpsEachReleaseToItsLatest(t *testing.T) {
	root := copyTree(t, unitSpecFiles...)
	f := newFakeGitHub(t, map[string]fakeRelease{
		"zadykian/ikeward": {tag: "v0.9.0", files: map[string]string{"ikeward-linux-amd64": "a", "ikeward-linux-arm64": "b"}},
		"open-telemetry/opentelemetry-collector-releases": {tag: "v0.200.0", files: map[string]string{
			"otelcol-contrib_0.200.0_linux_amd64.deb": "c", "otelcol-contrib_0.200.0_linux_arm64.deb": "d",
		}, noDigest: map[string]bool{"otelcol-contrib_0.200.0_linux_arm64.deb": true}},
		// registry's latest is its pin, so it stays.
		"distribution/distribution": {tag: "v3.1.3"},
	})
	before := map[string]string{}
	for _, file := range unitSpecFiles {
		before[file] = readFile(t, filepath.Join(root, file))
	}
	tr := &tree{root: root, gh: f.client()}
	if err := tr.units(context.Background()); err != nil {
		t.Fatal(err)
	}
	ikeward := readFile(t, filepath.Join(root, "ubuntu/roles/ikeward/units.toml.tmpl"))
	if !strings.Contains(ikeward, "version = \"0.9.0\"\nurl = \"https://github.com/zadykian/ikeward/releases/download/v{version}/ikeward-linux-{arch}\"\n"+
		"sha256 = { amd64 = \""+sumOf("a")+"\", arm64 = \""+sumOf("b")+"\" }\npath = ") {
		t.Errorf("ikeward's spec:\n%s", ikeward)
	}
	otelcol := readFile(t, filepath.Join(root, "ubuntu/roles/otelcol/units.toml.tmpl"))
	if !strings.Contains(otelcol, "version = \"0.200.0\"\n") || !strings.Contains(otelcol, "sha256 = { amd64 = \""+sumOf("c")+"\", arm64 = \""+sumOf("d")+"\" }\n") {
		t.Errorf("otelcol's spec:\n%s", otelcol)
	}
	for _, file := range unitSpecFiles[2:] {
		if readFile(t, filepath.Join(root, file)) != before[file] {
			t.Errorf("%s changed; want it byte-equal", file)
		}
	}
	for _, file := range unitSpecFiles[:2] {
		if strings.Count(readFile(t, filepath.Join(root, file)), "\n") != strings.Count(before[file], "\n") {
			t.Errorf("%s gained or lost lines", file)
		}
	}
	wantMoves := []move{{"ikeward/binary.ikeward", "0.3.0", "0.9.0"}, {"otelcol/deb.otelcol", "0.162.0", "0.200.0"}}
	if !slices.Equal(tr.r.moves, wantMoves) {
		t.Errorf("moves %v; want %v", tr.r.moves, wantMoves)
	}
	var unchecked []string
	for _, p := range tr.r.unchecked {
		unchecked = append(unchecked, p.id+" "+p.where)
	}
	want := []string{
		"devtools/tree.devtools-dotnet ubuntu/roles/devtools/units.toml.tmpl:37",
		"devtools/tree.devtools-dotnet ubuntu/roles/devtools/units.toml.tmpl:42",
		"fans/dkms.fans ubuntu/roles/fans/units.toml.tmpl:12",
		"dotnet/tree.dotnet macos/roles/dotnet/units.toml.tmpl:10",
		"dotnet/tree.dotnet macos/roles/dotnet/units.toml.tmpl:15",
	}
	if !slices.Equal(unchecked, want) {
		t.Errorf("unchecked %q; want %q", unchecked, want)
	}
	for _, p := range f.asked {
		if strings.Contains(p, "fresh") {
			t.Errorf("asked %s; want the held Fresh left unread", p)
		}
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
	root := copyTree(t, "ubuntu/roles/ikeward/units.toml.tmpl")
	file := filepath.Join(root, "ubuntu/roles/ikeward/units.toml.tmpl")
	before := readFile(t, file)
	f := newFakeGitHub(t, map[string]fakeRelease{"zadykian/ikeward": {tag: "v0.2.0", files: map[string]string{
		"ikeward-linux-amd64": "a", "ikeward-linux-arm64": "b",
	}}})
	tr := &tree{root: root, gh: f.client()}
	if err := tr.units(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, file) != before || len(tr.r.moves) != 0 {
		t.Errorf("moves %v, or the spec changed; want ikeward left at its pin", tr.r.moves)
	}
	if len(tr.r.notes) != 1 || !strings.HasPrefix(tr.r.notes[0], "ikeward/binary.ikeward: GitHub's latest release, 0.2.0, is older than the pin 0.3.0") {
		t.Errorf("notes %q; want ikeward's", tr.r.notes)
	}
}

func TestUnitsFailsOnAMissingFile(t *testing.T) {
	root := copyTree(t, "ubuntu/roles/ikeward/units.toml.tmpl")
	f := newFakeGitHub(t, map[string]fakeRelease{"zadykian/ikeward": {tag: "v0.9.0", files: map[string]string{"ikeward-linux-amd64": "a"}}})
	err := (&tree{root: root, gh: f.client()}).units(context.Background())
	if err == nil || !strings.Contains(err.Error(), "ikeward/binary.ikeward: release v0.9.0 of zadykian/ikeward has no file ikeward-linux-arm64") {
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
	if !slices.Equal(held, []string{"fresh/deb.fresh"}) {
		t.Errorf("held %v; want Fresh alone", held)
	}
	if want := []string{"devtools/tree.devtools-dotnet", "devtools/tree.devtools-dotnet", "fans/dkms.fans", "dotnet/tree.dotnet", "dotnet/tree.dotnet"}; !slices.Equal(other, want) {
		t.Errorf("unchecked %v; want %v", other, want)
	}
}
