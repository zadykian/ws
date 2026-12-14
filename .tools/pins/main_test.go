package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunBumpsEachKindAndWritesTheBody(t *testing.T) {
	root := writeTree(t, merged(fakeSpecs, map[string]string{gatePinsFile: fakeGates, miseFile: fakeMiseFile,
		metadataFile: fakeMetadataFile, imageFile: fakeImageFile, castingFile: fakeCastingFile}))
	// Each gate's and each unit's release is its pin's but a's, so that the others stay.
	releases := gateReleases(t, map[string]string{"a": "v2.0.0", "b": "b-v1.0.0", "c": "v1.0.0", "d": "v1.0.0"})
	for _, repo := range []string{"o/a", "o/b", "o/c"} {
		releases[repo] = fakeRelease{tag: "v1.0.0"}
	}
	releases["jdx/mise"] = miseRelease("2.0.0")
	releases["SigNoz/signoz"] = fakeRelease{tag: "v2.0.0"}
	bin, _ := fakeMise(t, nil)
	tr := &tree{root: root, gh: newFakeGitHub(t, releases).client(), miseBin: bin,
		images: imageServer(t, []string{"20000101", "20000301"}, "amd64", "arm64")}
	var out bytes.Buffer
	if err := tr.run(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	moves := "a 1.0.0 -> 2.0.0\nmise 1.0.0 -> 2.0.0\nincus/image 20000101 -> 20000301\n"
	if out.String() != moves {
		t.Errorf("printed %q; want %q", out.String(), moves)
	}
	body := readFile(t, filepath.Join(root, ".cache", "pins", "body.md"))
	for _, want := range []string{
		"# " + title + "\n\n## Problem\n\n`make pins` found the pins below",
		"\n## Changes\n\n- Moves each pin",
		"  a 1.0.0 -> 2.0.0\n  mise 1.0.0 -> 2.0.0\n",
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
	body := (&report{}).body()
	if !strings.Contains(body, "found each pin it reads at its newest release.\n\n## Changes\n\n- Holds") ||
		strings.Contains(body, "```") || strings.Count(body, "\n#") != 2 {
		t.Errorf("the body of no move:\n%s", body)
	}
}

func TestBodyNamesTheStepOfAMoveOnce(t *testing.T) {
	r := &report{moves: []move{{"guest:github:sinelaw/fresh", "1.0.0", "2.0.0"},
		{"host:github:sinelaw/fresh", "1.0.0", "2.0.0"}, {"macos:github:sinelaw/fresh", "1.0.0", "2.0.0"}}}
	if body := r.body(); strings.Count(body, "`internal/fresh/actions.txt`") != 1 {
		t.Errorf("the body names Fresh's action list %d times; want once:\n%s", strings.Count(body, "`internal/fresh/actions.txt`"), body)
	}
	if body := (&report{moves: []move{{"guest:go", "1.0.0", "2.0.0"}}}).body(); strings.Contains(body, "actions.txt") {
		t.Errorf("the body names Fresh's action list with no move of Fresh:\n%s", body)
	}
}
