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

func readFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name) //nolint:gosec // a file of the test's own
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// fakeGates is a fake tree's data file of the gates. a, b, c and d are GitHub releases' files: a's
// on two platforms, b's member names its version, and b's tag has a prefix. e comes from another
// host. f follows the pin of mise's tool s in the shared file of miseFiles.
const fakeGates = "# The gates' pins.\n" +
	"a 1.0.0 v{version} linux-amd64 https://github.com/gates/a/releases/download/{tag}/a_{version}_linux_amd64.tar.gz a " + zeros + "\n" +
	"a 1.0.0 v{version} darwin-arm64 https://github.com/gates/a/releases/download/{tag}/a_{version}_darwin_arm64.tar.gz a " + ones + "\n" +
	"# b's own line.\n" +
	"b 1.0.0 b-v{version} linux-amd64 https://github.com/gates/b/releases/download/{tag}/b-{version}-linux-amd64.tar.gz b-{version}-linux-amd64/b " + zeros + "\n" +
	"c 1.0.0 v{version} all https://github.com/gates/c/releases/download/{tag}/c - " + zeros + "\n" +
	"d 1.0.0 v{version} all https://github.com/gates/d/releases/download/{tag}/d - " + zeros + "\n" +
	"e 1.0.0 {version} all https://example.com/e/{version}/e.tar.gz - " + zeros + "\n" +
	"f internal/shared/tools.toml#github:example/s v{version} all https://example.com/f/{tag}/f.json - " + zeros + "\n"

// gatesTree writes a tree that holds the fake data file of the gates, and returns its root.
func gatesTree(t *testing.T) string {
	t.Helper()
	return writeTree(t, map[string]string{gatePinsFile: fakeGates})
}

// gateReleases returns the releases of the fake gates named in tags, at those tags, with a file
// for each platform's line.
func gateReleases(t *testing.T, tags map[string]string) map[string]fakeRelease {
	t.Helper()
	_, pins, err := parseGates(fakeGates)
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
		version, err := versionOf(tag, p.tag)
		if err != nil {
			version = tag
		}
		rel := fakeRelease{tag: tag, files: map[string]string{}, noDigest: map[string]bool{}}
		for _, l := range p.lines {
			name := path.Base(strings.NewReplacer("{tag}", tag, "{version}", version).Replace(l.fields[4]))
			rel.files[name] = p.name + " " + l.fields[3] + " " + version
		}
		out[repo] = rel
	}
	return out
}

// holdGate holds the gate name for the test alone.
func holdGate(t *testing.T, name string) {
	t.Helper()
	holds[name] = "a test's hold"
	t.Cleanup(func() { delete(holds, name) })
}

func TestGatesBumpsEachReleaseToItsLatest(t *testing.T) { //nolint:paralleltest // it sets holds, which other tests read
	root := gatesTree(t)
	holdGate(t, "d")
	// c's latest is its pin, so it stays.
	releases := gateReleases(t, map[string]string{"a": "v2.0.0", "b": "b-v3.0.0", "c": "v1.0.0"})
	// b's file has no digest, so its sum is the download's.
	releases["gates/b"].noDigest["b-3.0.0-linux-amd64.tar.gz"] = true
	f := newFakeGitHub(t, releases)
	tr := &tree{root: root, gh: f.client()}
	if err := tr.gates(context.Background()); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(fakeGates, "\n")
	lines[1] = strings.NewReplacer("1.0.0", "2.0.0", zeros, sumOf("a linux-amd64 2.0.0")).Replace(lines[1])
	lines[2] = strings.NewReplacer("1.0.0", "2.0.0", ones, sumOf("a darwin-arm64 2.0.0")).Replace(lines[2])
	lines[4] = strings.NewReplacer("1.0.0", "3.0.0", zeros, sumOf("b linux-amd64 3.0.0")).Replace(lines[4])
	if got, want := readFile(t, filepath.Join(root, gatePinsFile)), strings.Join(lines, "\n"); got != want {
		t.Errorf("the data file:\n%s\nwant:\n%s", got, want)
	}
	if want := []move{{"a", "1.0.0", "2.0.0"}, {"b", "1.0.0", "3.0.0"}}; !slices.Equal(tr.r.moves, want) {
		t.Errorf("moves %v; want %v", tr.r.moves, want)
	}
	if want := []pinAt{{"e", gatePinsFile + ":8"}}; !slices.Equal(tr.r.unchecked, want) {
		t.Errorf("unchecked %v; want %v", tr.r.unchecked, want)
	}
	for _, p := range f.asked {
		if strings.Contains(p, "gates/d") {
			t.Errorf("asked %s; want the held d left unread", p)
		}
	}
}

func TestGatesLeavesALatestOlderThanItsPin(t *testing.T) {
	t.Parallel()
	root := gatesTree(t)
	// a's latest is a patch of an older line, cut after the pin's release.
	tags := map[string]string{"a": "v0.9.1", "b": "b-v1.0.0", "c": "v1.0.0", "d": "v1.0.0"}
	tr := &tree{root: root, gh: newFakeGitHub(t, gateReleases(t, tags)).client()}
	if err := tr.gates(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(root, gatePinsFile)) != fakeGates || len(tr.r.moves) != 0 {
		t.Errorf("moves %v, or the file changed; want a left at its pin", tr.r.moves)
	}
	if want := []string{"a: GitHub's latest release, 0.9.1, is older than the pin 1.0.0, which stays."}; !slices.Equal(tr.r.notes, want) {
		t.Errorf("notes %q; want %q", tr.r.notes, want)
	}
}

// followersTree writes a tree that holds the fake gates, whose follower f the fake GitHub f serves,
// and the shared file at shared. It returns the root.
func followersTree(t *testing.T, f *fakeGitHub, shared string) string {
	t.Helper()
	return writeTree(t, map[string]string{
		gatePinsFile:                 strings.Replace(fakeGates, "https://example.com/f/", f.srv.URL+"/dl/gates/f/", 1),
		"internal/shared/tools.toml": shared,
	})
}

func TestFollowersRefreshTheSumsOfAToolThatMoved(t *testing.T) {
	t.Parallel()
	for name, shared := range map[string]string{
		"a key":   "[tools]\n\"github:example/s\" = \"1.2.0\"\n",
		"a table": "[tools.\"github:example/s\"]\nversion = \"1.2.0\"\nbin = \"s\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeGitHub(t, map[string]fakeRelease{"gates/f/v1.2.0": {files: map[string]string{"f.json": "f 1.2.0"}}})
			root := followersTree(t, f, shared)
			before := readFile(t, filepath.Join(root, gatePinsFile))
			tr := &tree{root: root, gh: f.client()}
			tr.r.moves = []move{{"a", "1.0.0", "2.0.0"}, {"macos:github:example/s", "1.0.0", "1.2.0"}}
			if err := tr.followers(context.Background()); err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(before, "\n")
			lines[8] = strings.Replace(lines[8], zeros, sumOf("f 1.2.0"), 1)
			if got, want := readFile(t, filepath.Join(root, gatePinsFile)), strings.Join(lines, "\n"); got != want {
				t.Errorf("the data file:\n%s\nwant:\n%s", got, want)
			}
			if want := []move{{"a", "1.0.0", "2.0.0"}, {"macos:github:example/s", "1.0.0", "1.2.0"}, {"f", "1.0.0", "1.2.0"}}; !slices.Equal(tr.r.moves, want) {
				t.Errorf("moves %v; want %v", tr.r.moves, want)
			}
		})
	}
}

func TestFollowersLeaveAToolThatStayed(t *testing.T) {
	t.Parallel()
	f := newFakeGitHub(t, nil)
	root := followersTree(t, f, "[tools]\n\"github:example/s\" = \"1.0.0\"\n")
	before := readFile(t, filepath.Join(root, gatePinsFile))
	tr := &tree{root: root, gh: f.client()}
	tr.r.moves = []move{{"guest:github:example/sx", "1.0.0", "2.0.0"}}
	if err := tr.followers(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(root, gatePinsFile)) != before || len(tr.r.moves) != 1 || len(f.asked) != 0 {
		t.Errorf("moves %v, asked %v, or the file changed; want f left", tr.r.moves, f.asked)
	}
}

func TestFollowersFailOnAToolTheFileLacks(t *testing.T) {
	t.Parallel()
	f := newFakeGitHub(t, nil)
	root := followersTree(t, f, "[tools]\n\"github:example/t\" = \"1.2.0\"\n")
	before := readFile(t, filepath.Join(root, gatePinsFile))
	tr := &tree{root: root, gh: f.client()}
	tr.r.moves = []move{{"host:github:example/s", "1.0.0", "1.2.0"}}
	err := tr.followers(context.Background())
	if err == nil || !strings.Contains(err.Error(), "gate f: ") || !strings.Contains(err.Error(), "pins no version of github:example/s") {
		t.Errorf("followers: %v; want the gate and the tool named", err)
	}
	if readFile(t, filepath.Join(root, gatePinsFile)) != before {
		t.Error("a failed refresh wrote the data file")
	}
}

func TestGatesFailsOnATagOffItsForm(t *testing.T) {
	t.Parallel()
	tr := &tree{root: gatesTree(t), gh: newFakeGitHub(t, map[string]fakeRelease{"gates/a": {tag: "release-2"}}).client()}
	err := tr.gates(context.Background())
	if err == nil || !strings.Contains(err.Error(), "the tag release-2 does not fit the form v{version}") {
		t.Errorf("gates: %v; want the tag named", err)
	}
}

func TestGatesFailsOnAMissingFile(t *testing.T) {
	t.Parallel()
	root := gatesTree(t)
	releases := gateReleases(t, map[string]string{"a": "v2.0.0"})
	delete(releases["gates/a"].files, "a_2.0.0_darwin_arm64.tar.gz")
	tr := &tree{root: root, gh: newFakeGitHub(t, releases).client()}
	err := tr.gates(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no file a_2.0.0_darwin_arm64.tar.gz") {
		t.Errorf("gates: %v; want the missing file named", err)
	}
	if readFile(t, filepath.Join(root, gatePinsFile)) != fakeGates {
		t.Error("a failed bump wrote the data file")
	}
}

func TestNewer(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		version, pin string
		want         bool
	}{
		{"1.10.0", "1.9.8", true},
		{"2026.12.0", "2026.11.9", true},
		{"1.0.1", "1.0", true},
		{"0.2.0", "0.3.0", false},
		{"1.0.0", "1.20.1", false},
		{"0.3.0", "0.3.0", false},
		{"1.0", "1.0.1", false},
	} {
		if got := newer(c.version, c.pin); got != c.want {
			t.Errorf("newer(%s, %s) = %v; want %v", c.version, c.pin, got, c.want)
		}
	}
}
func TestParseGatesFailsOnABrokenLine(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	_, pins, err := parseGates(readFile(t, filepath.Join(realRoot, gatePinsFile)))
	if err != nil {
		t.Fatal(err)
	}
	var names, followers []string
	for _, p := range pins {
		names = append(names, p.name)
		if file, tool, ok := p.follows(); ok {
			followers = append(followers, p.name)
			if _, err := toolVersion(filepath.Join(realRoot, file), tool); err != nil {
				t.Errorf("%s: %v", p.name, err)
			}
			continue
		}
		if _, ok := releaseRepo(p.lines[0].fields[4]); !ok {
			t.Errorf("%s's file is no GitHub release's", p.name)
		}
		if _, err := versionOf(strings.Replace(p.tag, "{version}", p.version, 1), p.tag); err != nil {
			t.Errorf("%s: %v", p.name, err)
		}
	}
	want := []string{"actionlint", "gitleaks", "golangci-lint", "lazygit-schema", "lychee", "rumdl",
		"shellcheck", "shfmt", "stylua", "tombi", "vale", "zizmor"}
	if !slices.Equal(names, want) {
		t.Errorf("gates %v; want %v", names, want)
	}
	if !slices.Equal(followers, []string{"lazygit-schema"}) {
		t.Errorf("gates that follow a tool of mise's %v; want lazygit-schema", followers)
	}
}
