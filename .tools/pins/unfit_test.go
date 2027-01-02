package main

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// a's release does not fit its pin, and b's and c's move by the same run.
func TestGatesKeepsAPinItsReleaseDoesNotFit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ tag, missing, note string }{
		"a file missing": {
			tag: "v2.0.0", missing: "a_2.0.0_darwin_arm64.tar.gz",
			note: "a stays at 1.0.0: release v2.0.0 of gates/a has no file a_2.0.0_darwin_arm64.tar.gz.",
		},
		"a tag of another form": {tag: "release-2", note: "a stays at 1.0.0: the tag release-2 does not fit the form v{version}."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := gatesTree(t)
			releases := gateReleases(t, map[string]string{"a": c.tag, "b": "b-v3.0.0", "c": "v2.0.0", "d": "v1.0.0"})
			delete(releases["gates/a"].files, c.missing)
			tr := &tree{root: root, gh: newFakeGitHub(t, releases).client()}
			if err := tr.gates(context.Background()); err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(fakeGates, "\n")
			lines[4] = strings.NewReplacer("1.0.0", "3.0.0", zeros, sumOf("b linux-amd64 3.0.0")).Replace(lines[4])
			lines[5] = strings.NewReplacer("1.0.0", "2.0.0", zeros, sumOf("c all 2.0.0")).Replace(lines[5])
			if got, want := readFile(t, filepath.Join(root, gatePinsFile)), strings.Join(lines, "\n"); got != want {
				t.Errorf("the data file:\n%s\nwant:\n%s", got, want)
			}
			if want := []move{{"b", "1.0.0", "3.0.0"}, {"c", "1.0.0", "2.0.0"}}; !slices.Equal(tr.r.moves, want) {
				t.Errorf("moves %v; want %v", tr.r.moves, want)
			}
			if want := []string{c.note}; !slices.Equal(tr.r.notes, want) {
				t.Errorf("notes %q; want %q", tr.r.notes, want)
			}
		})
	}
}

// A file that the release lists and its host does not serve is no release without the file.
func TestGatesFailsOnAFailedDownload(t *testing.T) {
	t.Parallel()
	root := gatesTree(t)
	f := newFakeGitHub(t, nil)
	tr := &tree{root: root, gh: f.client()}
	tr.gh.releases["gates/a"] = release{Tag: "v2.0.0", Assets: []asset{{Name: "a_2.0.0_linux_amd64.tar.gz", URL: f.srv.URL + "/dl/gates/a/gone"}}}
	err := tr.gates(context.Background())
	if err == nil || !strings.Contains(err.Error(), "gate a: ") || !strings.Contains(err.Error(), "404") {
		t.Errorf("gates: %v; want the gate and the status named", err)
	}
	if readFile(t, filepath.Join(root, gatePinsFile)) != fakeGates || len(tr.r.notes) != 0 {
		t.Errorf("notes %q, or a failed bump wrote the data file", tr.r.notes)
	}
}

// A tag form that does not end in {version} is a fault of the data file, not of the release.
func TestGatesFailsOnABrokenTagForm(t *testing.T) {
	t.Parallel()
	gates := strings.ReplaceAll(fakeGates, "a 1.0.0 v{version} ", "a 1.0.0 v{version}-x ")
	root := writeTree(t, map[string]string{gatePinsFile: gates})
	tr := &tree{root: root, gh: newFakeGitHub(t, gateReleases(t, map[string]string{"a": "v2.0.0"})).client()}
	err := tr.gates(context.Background())
	if err == nil || !strings.Contains(err.Error(), "gate a: the tag form v{version}-x ") {
		t.Errorf("gates: %v; want the gate and its form named", err)
	}
	if readFile(t, filepath.Join(root, gatePinsFile)) != gates || len(tr.r.notes) != 0 {
		t.Errorf("notes %q, or a failed bump wrote the data file", tr.r.notes)
	}
}

// a's release does not fit its pin, and b's moves by the same run.
func TestUnitsKeepsAPinItsReleaseDoesNotFit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rel  fakeRelease
		note string
	}{
		"a file missing": {
			rel:  fakeRelease{tag: "v2.0.0", files: map[string]string{"a-linux-amd64": "a"}},
			note: "x/binary.a stays at 1.0.0: release v2.0.0 of o/a has no file a-linux-arm64.",
		},
		"a tag of another form": {
			rel:  fakeRelease{tag: "release-2", files: map[string]string{"a-linux-amd64": "a", "a-linux-arm64": "b"}},
			note: "x/binary.a stays at 1.0.0: the tag release-2 does not fit the form v{version}.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// One spec holds both, so the write of b's move must leave a's lines.
			file := "ubuntu/roles/x/units.toml.tmpl"
			spec := binarySpec + "\n" + debSpec
			root := writeTree(t, map[string]string{file: spec})
			tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{
				"o/a": c.rel,
				"o/b": {tag: "v2.0.0", files: map[string]string{"b_2.0.0_linux_amd64.deb": "c", "b_2.0.0_linux_arm64.deb": "d"}},
			}).client()}
			if err := tr.units(context.Background()); err != nil {
				t.Fatal(err)
			}
			bumped := strings.NewReplacer("\"1.0.0\"", "\"2.0.0\"", zeros, sumOf("c"), ones, sumOf("d"))
			if got, want := readFile(t, filepath.Join(root, file)), binarySpec+"\n"+bumped.Replace(debSpec); got != want {
				t.Errorf("the spec:\n%s\nwant:\n%s", got, want)
			}
			if want := []move{{"x/deb.b", "1.0.0", "2.0.0"}}; !slices.Equal(tr.r.moves, want) {
				t.Errorf("moves %v; want %v", tr.r.moves, want)
			}
			if want := []string{c.note}; !slices.Equal(tr.r.notes, want) {
				t.Errorf("notes %q; want %q", tr.r.notes, want)
			}
		})
	}
}

func TestUnitsFailsOnAFailedDownload(t *testing.T) {
	t.Parallel()
	file := "ubuntu/roles/x/units.toml.tmpl"
	root := writeTree(t, map[string]string{file: binarySpec})
	f := newFakeGitHub(t, nil)
	tr := &tree{root: root, gh: f.client()}
	tr.gh.releases["o/a"] = release{Tag: "v2.0.0", Assets: []asset{{Name: "a-linux-amd64", URL: f.srv.URL + "/dl/o/a/gone"}}}
	err := tr.units(context.Background())
	if err == nil || !strings.Contains(err.Error(), "x/binary.a: ") || !strings.Contains(err.Error(), "404") {
		t.Errorf("units: %v; want the unit and the status named", err)
	}
	if readFile(t, filepath.Join(root, file)) != binarySpec || len(tr.r.notes) != 0 {
		t.Errorf("notes %q, or a failed bump wrote the spec", tr.r.notes)
	}
}

// The file missing is the last one read, so a sum written before it would show.
func TestMiseReleaseKeepsAPinItsReleaseDoesNotFit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rel  fakeRelease
		note string
	}{
		"a file missing": {
			rel:  miseReleaseOf("2.0.0", "linux-x64"),
			note: "mise stays at 1.0.0: release v2.0.0 of jdx/mise has no file mise-v2.0.0-macos-arm64.tar.zst.",
		},
		"a tag of another form": {
			rel:  fakeRelease{tag: "release-2"},
			note: "mise stays at 1.0.0: the tag release-2 does not fit the form v{version}.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := writeTree(t, map[string]string{miseFile: fakeMiseFile})
			tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{"jdx/mise": c.rel}).client()}
			if err := tr.miseRelease(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := readFile(t, filepath.Join(root, miseFile)); got != fakeMiseFile {
				t.Errorf("the file:\n%s\nwant:\n%s", got, fakeMiseFile)
			}
			if len(tr.r.moves) != 0 {
				t.Errorf("moves %v; want none", tr.r.moves)
			}
			if want := []string{c.note}; !slices.Equal(tr.r.notes, want) {
				t.Errorf("notes %q; want %q", tr.r.notes, want)
			}
		})
	}
}

func TestMiseReleaseFailsOnAFailedDownload(t *testing.T) {
	t.Parallel()
	root := writeTree(t, map[string]string{miseFile: fakeMiseFile})
	f := newFakeGitHub(t, nil)
	tr := &tree{root: root, gh: f.client()}
	tr.gh.releases["jdx/mise"] = release{Tag: "v2.0.0", Assets: []asset{{Name: "mise-v2.0.0-linux-x64.tar.zst", URL: f.srv.URL + "/dl/jdx/mise/gone"}}}
	err := tr.miseRelease(context.Background())
	if err == nil || !strings.Contains(err.Error(), "mise: ") || !strings.Contains(err.Error(), "404") {
		t.Errorf("miseRelease: %v; want mise and the status named", err)
	}
	if readFile(t, filepath.Join(root, miseFile)) != fakeMiseFile || len(tr.r.notes) != 0 {
		t.Errorf("notes %q, or a failed bump wrote the file", tr.r.notes)
	}
}

// "At its newest release" would be false of a pin that stays below one.
func TestBodyOfNoMovePointsToThePinsThatStay(t *testing.T) {
	t.Parallel()
	r := &report{}
	if !r.keeps("a", "1.0.0", &unfitError{why: "release v2.0.0 of o/a has no file a"}) {
		t.Fatal("keeps = false; want the pin kept")
	}
	body := r.body()
	if strings.Contains(body, "at its newest release") || !strings.Contains(body, "moved no pin. The notes below name") ||
		!strings.Contains(body, "\n- a stays at 1.0.0: release v2.0.0 of o/a has no file a.\n") {
		t.Errorf("the body of no move and a pin that stays:\n%s", body)
	}
}
