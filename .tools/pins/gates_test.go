package main

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// realRoot is the tree's root, from the package's directory.
const realRoot = "../.."

// copyTree copies the tree's files named into a temp root, and returns the root.
func copyTree(t *testing.T, files ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(realRoot, f)) //nolint:gosec // a file of the tree
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, f)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, f), data, 0o600); err != nil { //nolint:gosec // G703: a file of the test's own directory
			t.Fatal(err)
		}
	}
	return root
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name) //nolint:gosec // a file of the test's own
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// gateReleases returns the releases of the gates named in tags, at those tags, with a file for
// each platform's line of the data file text.
func gateReleases(t *testing.T, text string, tags map[string]string) map[string]fakeRelease {
	t.Helper()
	_, pins, err := parseGates(text)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]fakeRelease{}
	for _, p := range pins {
		tag, ok := tags[p.name]
		if !ok {
			continue
		}
		repo, _ := releaseRepo(p.lines[0].fields[4])
		version := strings.TrimPrefix(strings.TrimPrefix(tag, "lychee-"), "v")
		rel := fakeRelease{tag: tag, files: map[string]string{}, noDigest: map[string]bool{}}
		for _, l := range p.lines {
			name := path.Base(strings.NewReplacer("{tag}", tag, "{version}", version).Replace(l.fields[4]))
			rel.files[name] = p.name + " " + l.fields[3] + " " + version
		}
		out[repo] = rel
	}
	return out
}

func gateLines(t *testing.T, text, name string) []string {
	t.Helper()
	_, pins, err := parseGates(text)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pins {
		if p.name == name {
			var lines []string
			for _, l := range p.lines {
				lines = append(lines, strings.Join(l.fields, " "))
			}
			return lines
		}
	}
	t.Fatalf("no gate %s", name)
	return nil
}

func TestGatesBumpsEachReleaseToItsLatest(t *testing.T) {
	root := copyTree(t, gatePinsFile)
	file := filepath.Join(root, gatePinsFile)
	before := readFile(t, file)
	tags := map[string]string{"lychee": "lychee-v9.1.0", "golangci-lint": "v9.2.0", "rumdl": "v9.3.0"}
	for _, name := range []string{"actionlint", "gitleaks", "shellcheck", "shfmt", "stylua", "tombi", "vale", "zizmor"} {
		_, pins, _ := parseGates(before)
		for _, p := range pins {
			if p.name == name {
				tags[name] = strings.Replace(p.tag, "{version}", p.version, 1)
			}
		}
	}
	releases := gateReleases(t, before, tags)
	// rumdl's files have no digest, so their sums are the downloads'.
	for name := range releases["rvben/rumdl"].files {
		releases["rvben/rumdl"].noDigest[name] = true
	}
	f := newFakeGitHub(t, releases)
	tr := &tree{root: root, gh: f.client()}
	if err := tr.gates(context.Background()); err != nil {
		t.Fatal(err)
	}
	after := readFile(t, file)
	for _, name := range []string{"lychee", "golangci-lint", "rumdl"} {
		for _, line := range gateLines(t, after, name) {
			fields := strings.Fields(line)
			want := strings.TrimPrefix(strings.TrimPrefix(tags[name], "lychee-"), "v")
			if fields[1] != want || fields[6] != sumOf(name+" "+fields[3]+" "+want) {
				t.Errorf("%s's line %q; want version %s and the sum of its file", name, line, want)
			}
		}
	}
	if got := gateLines(t, after, "golangci-lint")[0]; !strings.Contains(got, " golangci-lint-{version}-linux-amd64/golangci-lint ") {
		t.Errorf("golangci-lint's line %q; want its member left with {version}", got)
	}
	for _, name := range []string{"shfmt", "go", "lazygit-schema", "vale"} {
		if !slices.Equal(gateLines(t, before, name), gateLines(t, after, name)) {
			t.Errorf("%s's lines changed; want them byte-equal", name)
		}
	}
	if strings.Count(before, "\n") != strings.Count(after, "\n") || !strings.HasPrefix(after, "# The gates' pins") {
		t.Error("the file's comments or lines moved")
	}
	wantMoves := []move{{"golangci-lint", "2.15.0", "9.2.0"}, {"lychee", "0.24.2", "9.1.0"}, {"rumdl", "0.2.78", "9.3.0"}}
	if !slices.Equal(tr.r.moves, wantMoves) {
		t.Errorf("moves %v; want %v", tr.r.moves, wantMoves)
	}
	if len(tr.r.unchecked) != 1 || tr.r.unchecked[0].id != "go" || !strings.HasPrefix(tr.r.unchecked[0].where, gatePinsFile+":") {
		t.Errorf("unchecked %v; want go alone, with its line", tr.r.unchecked)
	}
	for _, p := range f.asked {
		if strings.Contains(p, "lazygit") {
			t.Errorf("asked %s; want the held lazygit-schema left unread", p)
		}
	}
}

func TestGatesLeavesALatestOlderThanItsPin(t *testing.T) {
	root := copyTree(t, gatePinsFile)
	file := filepath.Join(root, gatePinsFile)
	before := readFile(t, file)
	_, pins, err := parseGates(before)
	if err != nil {
		t.Fatal(err)
	}
	tags := map[string]string{}
	for _, p := range pins {
		tags[p.name] = strings.Replace(p.tag, "{version}", p.version, 1)
	}
	// zizmor's latest is a patch of an older line, cut after the pin's release.
	tags["zizmor"] = "v1.0.0"
	tr := &tree{root: root, gh: newFakeGitHub(t, gateReleases(t, before, tags)).client()}
	if err := tr.gates(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, file) != before || len(tr.r.moves) != 0 {
		t.Errorf("moves %v, or the file changed; want zizmor left at its pin", tr.r.moves)
	}
	if len(tr.r.notes) != 1 || !strings.HasPrefix(tr.r.notes[0], "zizmor: GitHub's latest release, 1.0.0, is older than the pin 1.30.1") {
		t.Errorf("notes %q; want zizmor's", tr.r.notes)
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		version, pin string
		want         bool
	}{
		{"1.10.0", "1.9.9", true},
		{"2026.12.0", "2026.11.9", true},
		{"1.0.1", "1.0", true},
		{"0.2.0", "0.3.0", false},
		{"1.0.0", "1.30.1", false},
		{"0.3.0", "0.3.0", false},
		{"1.0", "1.0.1", false},
	} {
		if got := newer(c.version, c.pin); got != c.want {
			t.Errorf("newer(%s, %s) = %v; want %v", c.version, c.pin, got, c.want)
		}
	}
}

func TestGatesFailsOnATagOffItsForm(t *testing.T) {
	root := copyTree(t, gatePinsFile)
	f := newFakeGitHub(t, map[string]fakeRelease{"rhysd/actionlint": {tag: "release-2"}})
	tr := &tree{root: root, gh: f.client()}
	err := tr.gates(context.Background())
	if err == nil || !strings.Contains(err.Error(), "the tag release-2 does not fit the form v{version}") {
		t.Errorf("gates: %v; want the tag named", err)
	}
}

func TestGatesFailsOnAMissingFile(t *testing.T) {
	root := copyTree(t, gatePinsFile)
	before := readFile(t, filepath.Join(root, gatePinsFile))
	releases := gateReleases(t, before, map[string]string{"actionlint": "v9.0.0"})
	delete(releases["rhysd/actionlint"].files, "actionlint_9.0.0_darwin_arm64.tar.gz")
	tr := &tree{root: root, gh: newFakeGitHub(t, releases).client()}
	err := tr.gates(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no file actionlint_9.0.0_darwin_arm64.tar.gz") {
		t.Errorf("gates: %v; want the missing file named", err)
	}
	if readFile(t, filepath.Join(root, gatePinsFile)) != before {
		t.Error("a failed bump wrote the data file")
	}
}

func TestParseGatesFailsOnABrokenLine(t *testing.T) {
	for _, text := range []string{
		"a 1 v{version} linux-amd64 https://x -\n",
		"a 1 v{version} linux-amd64 https://x -  sum\n",
		"a 1 v{version} linux-amd64 https://x - s\na 2 v{version} linux-arm64 https://x - s\n",
	} {
		if _, _, err := parseGates(text); err == nil {
			t.Errorf("parseGates(%q) passed; want a failure", text)
		}
	}
}

func TestTreesPinsAreFound(t *testing.T) {
	_, pins, err := parseGates(readFile(t, filepath.Join(realRoot, gatePinsFile)))
	if err != nil {
		t.Fatal(err)
	}
	var names, unread []string
	for _, p := range pins {
		names = append(names, p.name)
		if _, ok := releaseRepo(p.lines[0].fields[4]); !ok {
			unread = append(unread, p.name)
		}
		if _, err := versionOf(strings.Replace(p.tag, "{version}", p.version, 1), p.tag); err != nil {
			t.Errorf("%s: %v", p.name, err)
		}
	}
	want := []string{"actionlint", "go", "gitleaks", "golangci-lint", "lazygit-schema", "lychee", "rumdl",
		"shellcheck", "shfmt", "stylua", "tombi", "vale", "zizmor"}
	if !slices.Equal(names, want) {
		t.Errorf("gates %v; want %v", names, want)
	}
	if !slices.Equal(unread, []string{"go", "lazygit-schema"}) {
		t.Errorf("gates of no GitHub release %v; want go and the held lazygit-schema", unread)
	}
}
