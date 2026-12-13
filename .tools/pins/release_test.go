package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/setup"
)

// miseRelease returns jdx/mise's release at version, with a file for each target that ws pins.
func miseRelease(version string) fakeRelease {
	rel := fakeRelease{tag: "v" + version, files: map[string]string{}}
	for target := range setup.PinnedMise.Sums {
		rel.files["mise-v"+version+"-"+target+".tar.zst"] = "mise " + target
	}
	return rel
}

func TestMiseReleaseBumpsTheVersionAndEachSum(t *testing.T) {
	root := copyTree(t, miseFile)
	before := readFile(t, filepath.Join(root, miseFile))
	tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{"jdx/mise": miseRelease("2027.1.0")}).client()}
	if err := tr.miseRelease(context.Background()); err != nil {
		t.Fatal(err)
	}
	after := strings.Split(readFile(t, filepath.Join(root, miseFile)), "\n")
	pins := findGoPins(after, "var PinnedMise = ")
	if got := goValue(after[pins.strings["Version:"]]); got != "2027.1.0" {
		t.Errorf("Version %q; want 2027.1.0", got)
	}
	for target, i := range pins.sums {
		if goValue(after[i]) != sumOf("mise "+target) {
			t.Errorf("%s's line %q; want its file's sum", target, after[i])
		}
	}
	if len(after) != strings.Count(before, "\n")+1 || len(pins.sums) != len(setup.PinnedMise.Sums) {
		t.Error("the file gained or lost lines or sums")
	}
	if !slices.Equal(tr.r.moves, []move{{"mise", setup.PinnedMise.Version, "2027.1.0"}}) {
		t.Errorf("moves %v", tr.r.moves)
	}
}

func TestMiseReleaseLeavesTheSameVersion(t *testing.T) {
	root := copyTree(t, miseFile)
	before := readFile(t, filepath.Join(root, miseFile))
	rel := fakeRelease{tag: "v" + setup.PinnedMise.Version}
	tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{"jdx/mise": rel}).client()}
	if err := tr.miseRelease(context.Background()); err != nil || readFile(t, filepath.Join(root, miseFile)) != before {
		t.Errorf("miseRelease of the pinned version: %v, or the file changed", err)
	}
}

func TestMiseReleaseLeavesALatestOlderThanItsPin(t *testing.T) {
	root := copyTree(t, miseFile)
	before := readFile(t, filepath.Join(root, miseFile))
	tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{"jdx/mise": miseRelease("2026.1.0")}).client()}
	if err := tr.miseRelease(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(root, miseFile)) != before || len(tr.r.moves) != 0 {
		t.Errorf("moves %v, or the file changed; want mise left at its pin", tr.r.moves)
	}
	if len(tr.r.notes) != 1 || !strings.HasPrefix(tr.r.notes[0], "mise: GitHub's latest release, 2026.1.0, is older than the pin ") {
		t.Errorf("notes %q; want mise's", tr.r.notes)
	}
}

// imageServer serves Ubuntu's cloud images by version: an index of dated releases, and the
// SHA256SUMS of the newest that lists the files of the architectures named.
func imageServer(t *testing.T, dates []string, arches ...string) string {
	t.Helper()
	newest := slices.Max(dates)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/26.04/":
			for _, d := range dates {
				_, _ = w.Write([]byte(`<a href="release-` + d + `/">release-` + d + `/</a>` + "\n"))
			}
			_, _ = w.Write([]byte(`<a href="current/">current/</a>` + "\n"))
		case "/releases/26.04/release-" + newest + "/SHA256SUMS":
			_, _ = w.Write([]byte(sumOf("x") + " *ubuntu-26.04-server-cloudimg-amd64.img\n"))
			for _, a := range arches {
				_, _ = w.Write([]byte(sumOf(a) + " *ubuntu-26.04-server-cloudimg-" + a + "-root.tar.xz\n"))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/releases"
}

func TestImageBumpsTheDateAndEachSum(t *testing.T) {
	root := copyTree(t, metadataFile, imageFile)
	tr := &tree{root: root, gh: newGitHub("http://127.0.0.1:1", ""), images: imageServer(t, []string{"20261108", "20261215", "20261201"}, "amd64", "arm64")}
	if err := tr.image(context.Background()); err != nil {
		t.Fatal(err)
	}
	meta := readFile(t, filepath.Join(root, metadataFile))
	img := readFile(t, filepath.Join(root, imageFile))
	if !strings.Contains(meta, "\timageRelease = \"20261215\"\n") ||
		!strings.Contains(img, "\t\"amd64\": \""+sumOf("amd64")+"\",\n\t\"arm64\": \""+sumOf("arm64")+"\",\n") {
		t.Errorf("the image's pins:\n%s\n%s", meta, img)
	}
	if !slices.Equal(tr.r.moves, []move{{"incus/image", "20261108", "20261215"}}) {
		t.Errorf("moves %v", tr.r.moves)
	}
}

func TestImageLeavesTheSameDate(t *testing.T) {
	root := copyTree(t, metadataFile, imageFile)
	before := readFile(t, filepath.Join(root, metadataFile)) + readFile(t, filepath.Join(root, imageFile))
	tr := &tree{root: root, gh: newGitHub("http://127.0.0.1:1", ""), images: imageServer(t, []string{"20261001", "20261108"})}
	if err := tr.image(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(root, metadataFile))+readFile(t, filepath.Join(root, imageFile)) != before || len(tr.r.moves) != 0 {
		t.Error("the same date moved the image")
	}
}

func TestImageFailsOnAMissingSum(t *testing.T) {
	root := copyTree(t, metadataFile, imageFile)
	before := readFile(t, filepath.Join(root, imageFile))
	tr := &tree{root: root, gh: newGitHub("http://127.0.0.1:1", ""), images: imageServer(t, []string{"20261215"}, "amd64")}
	err := tr.image(context.Background())
	if err == nil || !strings.Contains(err.Error(), "lists no ubuntu-26.04-server-cloudimg-arm64-root.tar.xz") {
		t.Errorf("image: %v; want the missing file named", err)
	}
	if readFile(t, filepath.Join(root, imageFile)) != before {
		t.Error("a failed bump wrote the image's sums")
	}
}

func TestSignozIsNotedAlone(t *testing.T) {
	root := copyTree(t, castingFile)
	before := readFile(t, filepath.Join(root, castingFile))
	tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{"SigNoz/signoz": {tag: "v0.200.0"}}).client()}
	if err := tr.signoz(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(tr.r.notes) != 1 || !strings.HasPrefix(tr.r.notes[0], "SigNoz: 0.200.0 is out; the casting pins 0.") {
		t.Errorf("notes %q; want SigNoz's", tr.r.notes)
	}
	if readFile(t, filepath.Join(root, castingFile)) != before || len(tr.r.moves) != 0 {
		t.Error("the casting moved")
	}
}

func TestTreesGoPinsAreFound(t *testing.T) {
	lines := strings.Split(readFile(t, filepath.Join(realRoot, miseFile)), "\n")
	pins := findGoPins(lines, "var PinnedMise = ")
	got := setup.MiseRelease{Version: goValue(lines[pins.strings["Version:"]]), Sums: map[string]string{}}
	for target, i := range pins.sums {
		got.Sums[target] = goValue(lines[i])
	}
	if got.Version != setup.PinnedMise.Version || len(got.Sums) != len(setup.PinnedMise.Sums) {
		t.Errorf("the text of %s gives %v; want setup.PinnedMise", miseFile, got)
	}
	for target, sum := range setup.PinnedMise.Sums {
		if got.Sums[target] != sum {
			t.Errorf("the text of %s gives %s's sum %q; want %q", miseFile, target, got.Sums[target], sum)
		}
	}
	meta := strings.Split(readFile(t, filepath.Join(realRoot, metadataFile)), "\n")
	metaPins := findGoPins(meta, "")
	if goValue(meta[metaPins.strings["imageVersion ="]]) != "26.04" || len(goValue(meta[metaPins.strings["imageRelease ="]])) != 8 {
		t.Errorf("%s's image version and date are not found", metadataFile)
	}
	img := readFile(t, filepath.Join(realRoot, imageFile))
	if sums := findGoPins(strings.Split(img, "\n"), "var imageSHA256 = ").sorted(); !slices.Equal(sums, []string{"amd64", "arm64"}) {
		t.Errorf("%s's sums %v; want amd64 and arm64", imageFile, sums)
	}
	if !strings.Contains(img, "/releases/%s/release-%s/ubuntu-%s-server-cloudimg-%s-root.tar.xz") {
		t.Errorf("%s's URL is not of the form that make pins reads", imageFile)
	}
	if signozImage.FindString(readFile(t, filepath.Join(realRoot, castingFile))) == "" {
		t.Errorf("%s pins no SigNoz image that make pins reads", castingFile)
	}
}
