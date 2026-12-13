package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunWritesTheBodyAndPrintsTheMoves(t *testing.T) {
	root := copyTree(t, gatePinsFile)
	releases := gateReleases(t, readFile(t, filepath.Join(root, gatePinsFile)), map[string]string{"zizmor": "v9.0.0"})
	bin, _ := fakeMise(t, nil)
	tr := &tree{root: root, gh: newFakeGitHub(t, releases).client(), miseBin: bin}
	tr.gh.releases = map[string]release{}
	// Every other gate's release is its pin's, so that it stays.
	_, pins, _ := parseGates(readFile(t, filepath.Join(root, gatePinsFile)))
	for _, p := range pins {
		if repo, ok := releaseRepo(p.lines[0].fields[4]); ok && p.name != "zizmor" {
			tr.gh.releases[repo] = release{Tag: strings.Replace(p.tag, "{version}", p.version, 1)}
		}
	}
	var out bytes.Buffer
	if err := tr.run(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "zizmor 1.30.1 -> 9.0.0\n" {
		t.Errorf("printed %q; want the one move", out.String())
	}
	body := readFile(t, filepath.Join(root, ".cache", "pins", "body.md"))
	for _, want := range []string{
		"# " + title + "\n\n## Problem\n\n`make pins` found the pins below",
		"\n## Changes\n\n- Moves each pin",
		"  zizmor 1.30.1 -> 9.0.0\n",
		"`fresh/deb.fresh`, as its version holds",
		"`lazygit-schema`, as it follows",
		"- Unchecked, bumped by hand: `go` (`.tools/gate-pins.txt:",
		"- Out of scope: go.mod and go.sum",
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
