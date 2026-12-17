package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunBumpsEachKindAndWritesTheBody(t *testing.T) {
	t.Parallel()
	// Each gate's and each unit's release is its pin's but a's, so that the others stay. mise's
	// tool s moves, and with it the gate f that follows it.
	releases := gateReleases(t, map[string]string{"a": "v2.0.0", "b": "b-v1.0.0", "c": "v1.0.0", "d": "v1.0.0"})
	for _, repo := range []string{"o/a", "o/b", "o/c"} {
		releases[repo] = fakeRelease{tag: "v1.0.0"}
	}
	releases["gates/f/v1.2.0"] = fakeRelease{files: map[string]string{"f.json": "f 1.2.0"}}
	releases["jdx/mise"] = miseRelease("2.0.0")
	releases["SigNoz/signoz"] = fakeRelease{tag: "v2.0.0"}
	f := newFakeGitHub(t, releases)
	gates := strings.Replace(fakeGates, "https://example.com/f/", f.srv.URL+"/dl/gates/f/", 1)
	root := writeMiseTree(t, merged(merged(fakeSpecs, miseFiles), map[string]string{gatePinsFile: gates, miseFile: fakeMiseFile,
		metadataFile: fakeMetadataFile, imageFile: fakeImageFile, castingFile: fakeCastingFile, modulesFile: "example.com/m@v1.0.0\n"}), miseLinks)
	bin, _ := fakeMise(t, map[string]string{"guest": outdatedJSON(entry("github:example/s", "1.2.0", sideFile(root, "guest", "shared/mise.toml")))})
	tr := &tree{root: root, gh: f.client(), miseBin: bin,
		images: imageServer(t, []string{"20000101", "20000301"}, "amd64", "arm64"),
		proxy:  moduleProxy(t, map[string]string{"example.com/m": "v1.1.0"})}
	var out bytes.Buffer
	if err := tr.run(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	moves := "a 1.0.0 -> 2.0.0\ncaddy/example.com/m v1.0.0 -> v1.1.0\nguest:github:example/s 1.0.0 -> 1.2.0\nf 1.0.0 -> 1.2.0\nmise 1.0.0 -> 2.0.0\n" +
		"incus/image 20000101 -> 20000301\n"
	if out.String() != moves {
		t.Errorf("printed %q; want %q", out.String(), moves)
	}
	if got := readFile(t, filepath.Join(root, gatePinsFile)); !strings.Contains(got, "/f.json - "+sumOf("f 1.2.0")+"\n") {
		t.Errorf("the data file lacks f's sum at 1.2.0:\n%s", got)
	}
	body := readFile(t, filepath.Join(root, ".cache", "pins", "body.md"))
	for _, want := range []string{
		"# " + title + "\n\n## Problem\n\n`make pins` found the pins below",
		"\n## Changes\n\n- Moves each pin",
		"  a 1.0.0 -> 2.0.0\n  caddy/example.com/m v1.0.0 -> v1.1.0\n  guest:github:example/s 1.0.0 -> 1.2.0\n  f 1.0.0 -> 1.2.0\n",
		"- Unchecked, bumped by hand: `e` (`" + gatePinsFile + ":8`), `d/dkms.d` (`ubuntu/roles/d/units.toml.tmpl:3`)",
		"- Out of scope: go.mod and go.sum",
		"- SigNoz: 2.0.0 is out; the casting pins 1.0.0.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the body lacks %q:\n%s", want, body)
		}
	}
}

func TestBodyOfNoMoveSaysSo(t *testing.T) {
	t.Parallel()
	body := (&report{}).body()
	if !strings.Contains(body, "found each pin it reads at its newest release.\n\n## Changes\n\n- Out of scope") ||
		strings.Contains(body, "```") || strings.Count(body, "\n#") != 2 {
		t.Errorf("the body of no move:\n%s", body)
	}
}

func TestBodyNamesTheStepOfAMoveOnce(t *testing.T) {
	t.Parallel()
	r := &report{moves: []move{{"guest:github:sinelaw/fresh", "1.0.0", "2.0.0"},
		{"host:github:sinelaw/fresh", "1.0.0", "2.0.0"}, {"macos:github:sinelaw/fresh", "1.0.0", "2.0.0"}}}
	if body := r.body(); strings.Count(body, "`internal/fresh/actions.txt`") != 1 {
		t.Errorf("the body names Fresh's action list %d times; want once:\n%s", strings.Count(body, "`internal/fresh/actions.txt`"), body)
	}
	if body := (&report{moves: []move{{"guest:go", "1.0.0", "2.0.0"}}}).body(); strings.Contains(body, "actions.txt") {
		t.Errorf("the body names Fresh's action list with no move of Fresh:\n%s", body)
	}
}

func TestBodyNamesEachHold(t *testing.T) { //nolint:paralleltest // it sets holds, which other tests read
	holdGate(t, "a")
	if body := (&report{}).body(); !strings.Contains(body, "\n- Holds, by `.tools/pins/holds.go`: `a`, as a test's hold.\n") {
		t.Errorf("the body lacks the hold:\n%s", body)
	}
}
