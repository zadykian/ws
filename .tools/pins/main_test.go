package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/setup"
)

func TestRunBumpsEachKindAndWritesTheBody(t *testing.T) {
	root := copyTree(t, append([]string{gatePinsFile, miseFile, metadataFile, imageFile, castingFile}, unitSpecFiles...)...)
	gates := readFile(t, filepath.Join(root, gatePinsFile))
	// Every gate's release is its pin's but zizmor's, so that the others stay.
	tags := map[string]string{}
	_, pins, _ := parseGates(gates)
	for _, p := range pins {
		tags[p.name] = strings.Replace(p.tag, "{version}", p.version, 1)
	}
	tags["zizmor"] = "v9.0.0"
	releases := gateReleases(t, gates, tags)
	releases["zadykian/ikeward"] = fakeRelease{tag: "v0.9.0", files: map[string]string{"ikeward-linux-amd64": "a", "ikeward-linux-arm64": "b"}}
	releases["open-telemetry/opentelemetry-collector-releases"] = fakeRelease{tag: "v0.162.0"}
	releases["distribution/distribution"] = fakeRelease{tag: "v3.1.3"}
	releases["jdx/mise"] = miseRelease("2027.1.0")
	releases["SigNoz/signoz"] = fakeRelease{tag: "v0.300.0"}
	bin, _ := fakeMise(t, nil)
	tr := &tree{root: root, gh: newFakeGitHub(t, releases).client(), miseBin: bin,
		images: imageServer(t, []string{"20261108", "20261215"}, "amd64", "arm64")}
	var out bytes.Buffer
	if err := tr.run(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	moves := "zizmor 1.30.1 -> 9.0.0\nikeward/binary.ikeward 0.3.0 -> 0.9.0\nmise " + setup.PinnedMise.Version +
		" -> 2027.1.0\nincus/image 20261108 -> 20261215\n"
	if out.String() != moves {
		t.Errorf("printed %q; want %q", out.String(), moves)
	}
	body := readFile(t, filepath.Join(root, ".cache", "pins", "body.md"))
	for _, want := range []string{
		"# " + title + "\n\n## Problem\n\n`make pins` found the pins below",
		"\n## Changes\n\n- Moves each pin",
		"  zizmor 1.30.1 -> 9.0.0\n  ikeward/binary.ikeward 0.3.0 -> 0.9.0\n",
		"`lazygit-schema`, as it follows",
		"- Unchecked, bumped by hand: `go` (`.tools/gate-pins.txt:",
		"`fans/dkms.fans` (`ubuntu/roles/fans/units.toml.tmpl:12`)",
		"- Out of scope: go.mod and go.sum",
		"- SigNoz: 0.300.0 is out; the casting pins 0.",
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
	r := &report{moves: []move{{"guest:github:sinelaw/fresh", "0.5.7", "0.9.9"},
		{"host:github:sinelaw/fresh", "0.5.7", "0.9.9"}, {"macos:github:sinelaw/fresh", "0.5.7", "0.9.9"}}}
	if body := r.body(); strings.Count(body, "`internal/fresh/actions.txt`") != 1 {
		t.Errorf("the body names Fresh's action list %d times; want once:\n%s", strings.Count(body, "`internal/fresh/actions.txt`"), body)
	}
	if body := (&report{moves: []move{{"guest:go", "1.27.3", "1.28.0"}}}).body(); strings.Contains(body, "actions.txt") {
		t.Errorf("the body names Fresh's action list with no move of Fresh:\n%s", body)
	}
}
