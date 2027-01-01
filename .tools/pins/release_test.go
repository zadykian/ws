package main

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/internal/setup"
)

// miseRelease returns jdx/mise's release at version, with a file for each target that ws pins.
func miseRelease(version string) fakeRelease {
	return miseReleaseOf(version, slices.Collect(maps.Keys(setup.PinnedMise.Sums))...)
}

// miseReleaseOf returns jdx/mise's release at version, with a file for each target named.
func miseReleaseOf(version string, targets ...string) fakeRelease {
	rel := fakeRelease{tag: "v" + version, files: map[string]string{}}
	for _, target := range targets {
		rel.files["mise-v"+version+"-"+target+".tar.zst"] = "mise " + target
	}
	return rel
}

// The pins of a fake tree: mise's release, the guests' image and SigNoz's casting.
const (
	fakeMiseFile = "package setup\n\nvar PinnedMise = MiseRelease{\n\tVersion: \"1.0.0\",\n\tSums: map[string]string{\n" +
		"\t\t\"linux-x64\":   \"" + zeros + "\",\n\t\t\"macos-arm64\": \"" + ones + "\",\n\t},\n}\n"
	fakeMetadataFile = "package incus\n\nconst (\n\timageVersion = \"1.04\"\n\timageRelease = \"20000101\"\n)\n"
	fakeImageFile    = "package incus\n\nvar imageSHA256 = map[string]string{\n\t\"amd64\": \"" + zeros + "\",\n\t\"arm64\": \"" + ones + "\",\n}\n"
	fakeCastingFile  = "services:\n  signoz:\n    image: signoz/signoz:v1.0.0@sha256:" + zeros + "\n"
)

// imageTree writes the fake tree's image, and returns its root.
func imageTree(t *testing.T) string {
	t.Helper()
	return writeTree(t, map[string]string{metadataFile: fakeMetadataFile, imageFile: fakeImageFile})
}

func TestMiseReleaseBumpsTheVersionAndEachSum(t *testing.T) {
	t.Parallel()
	root := writeTree(t, map[string]string{miseFile: fakeMiseFile})
	rel := miseReleaseOf("2.0.0", "linux-x64", "macos-arm64")
	tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{"jdx/mise": rel}).client()}
	if err := tr.miseRelease(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("\"1.0.0\"", "\"2.0.0\"", zeros, sumOf("mise linux-x64"), ones, sumOf("mise macos-arm64")).Replace(fakeMiseFile)
	if got := readFile(t, filepath.Join(root, miseFile)); got != want {
		t.Errorf("the file:\n%s\nwant:\n%s", got, want)
	}
	if !slices.Equal(tr.r.moves, []move{{"mise", "1.0.0", "2.0.0"}}) {
		t.Errorf("moves %v", tr.r.moves)
	}
}

func TestMiseReleaseLeavesTheSameVersion(t *testing.T) {
	t.Parallel()
	root := writeTree(t, map[string]string{miseFile: fakeMiseFile})
	tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{"jdx/mise": {tag: "v1.0.0"}}).client()}
	if err := tr.miseRelease(context.Background()); err != nil || readFile(t, filepath.Join(root, miseFile)) != fakeMiseFile {
		t.Errorf("miseRelease of the pinned version: %v, or the file changed", err)
	}
}

func TestMiseReleaseLeavesALatestOlderThanItsPin(t *testing.T) {
	t.Parallel()
	root := writeTree(t, map[string]string{miseFile: fakeMiseFile})
	rel := miseReleaseOf("0.9.0", "linux-x64", "macos-arm64")
	tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{"jdx/mise": rel}).client()}
	if err := tr.miseRelease(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(root, miseFile)) != fakeMiseFile || len(tr.r.moves) != 0 {
		t.Errorf("moves %v, or the file changed; want mise left at its pin", tr.r.moves)
	}
	if len(tr.r.notes) != 1 || !strings.HasPrefix(tr.r.notes[0], "mise: GitHub's latest release, 0.9.0, is older than the pin 1.0.0") {
		t.Errorf("notes %q; want mise's", tr.r.notes)
	}
}

// imageServer serves Ubuntu's cloud images of any version: an index of dated releases, and the
// SHA256SUMS of the newest that lists the files of the architectures named.
func imageServer(t *testing.T, dates []string, arches ...string) string {
	t.Helper()
	newest := slices.Max(dates)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		version, rest, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/releases/"), "/")
		switch {
		case !ok:
			http.NotFound(w, r)
		case rest == "":
			for _, d := range dates {
				_, _ = w.Write([]byte(`<a href="release-` + d + `/">release-` + d + `/</a>` + "\n"))
			}
			_, _ = w.Write([]byte(`<a href="current/">current/</a>` + "\n"))
		case rest == "release-"+newest+"/SHA256SUMS":
			// The list names the files by the version that the test's own request asks for.
			_, _ = w.Write([]byte(sumOf("x") + " *ubuntu-" + version + "-server-cloudimg-amd64.img\n")) //nolint:gosec // G705: a plain-text list to the test's own client
			for _, a := range arches {
				_, _ = w.Write([]byte(sumOf(a) + " *ubuntu-" + version + "-server-cloudimg-" + a + "-root.tar.xz\n")) //nolint:gosec // G705: a plain-text list to the test's own client
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/releases"
}

func TestImageBumpsTheDateAndEachSum(t *testing.T) {
	t.Parallel()
	root := imageTree(t)
	tr := &tree{root: root, gh: newGitHub("http://127.0.0.1:1", ""), images: imageServer(t, []string{"20000101", "20000301", "20000201"}, "amd64", "arm64")}
	if err := tr.image(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, filepath.Join(root, metadataFile)), strings.Replace(fakeMetadataFile, "20000101", "20000301", 1); got != want {
		t.Errorf("the image's date:\n%s\nwant:\n%s", got, want)
	}
	if got, want := readFile(t, filepath.Join(root, imageFile)), strings.NewReplacer(zeros, sumOf("amd64"), ones, sumOf("arm64")).Replace(fakeImageFile); got != want {
		t.Errorf("the image's sums:\n%s\nwant:\n%s", got, want)
	}
	if !slices.Equal(tr.r.moves, []move{{"incus/image", "20000101", "20000301"}}) {
		t.Errorf("moves %v", tr.r.moves)
	}
}

func TestImageLeavesTheSameDate(t *testing.T) {
	t.Parallel()
	root := imageTree(t)
	tr := &tree{root: root, gh: newGitHub("http://127.0.0.1:1", ""), images: imageServer(t, []string{"19991201", "20000101"})}
	if err := tr.image(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(root, metadataFile)) != fakeMetadataFile || readFile(t, filepath.Join(root, imageFile)) != fakeImageFile ||
		len(tr.r.moves) != 0 {
		t.Error("the same date moved the image")
	}
}

func TestImageFailsOnAMissingSum(t *testing.T) {
	t.Parallel()
	root := imageTree(t)
	tr := &tree{root: root, gh: newGitHub("http://127.0.0.1:1", ""), images: imageServer(t, []string{"20000301"}, "amd64")}
	err := tr.image(context.Background())
	if err == nil || !strings.Contains(err.Error(), "lists no ubuntu-1.04-server-cloudimg-arm64-root.tar.xz") {
		t.Errorf("image: %v; want the missing file named", err)
	}
	if readFile(t, filepath.Join(root, imageFile)) != fakeImageFile {
		t.Error("a failed bump wrote the image's sums")
	}
}

func TestSignozIsNotedAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ tag, note string }{
		"a newer release":       {tag: "v2.0.0", note: "SigNoz: 2.0.0 is out; the casting pins 1.0.0."},
		"a tag of another form": {tag: "release-2", note: "SigNoz stays at 1.0.0: the tag release-2 does not fit the form v{version}."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := writeTree(t, map[string]string{castingFile: fakeCastingFile})
			tr := &tree{root: root, gh: newFakeGitHub(t, map[string]fakeRelease{"SigNoz/signoz": {tag: c.tag}}).client()}
			if err := tr.signoz(context.Background()); err != nil {
				t.Fatal(err)
			}
			if want := []string{c.note}; !slices.Equal(tr.r.notes, want) {
				t.Errorf("notes %q; want %q", tr.r.notes, want)
			}
			if readFile(t, filepath.Join(root, castingFile)) != fakeCastingFile || len(tr.r.moves) != 0 {
				t.Error("the casting moved")
			}
		})
	}
}

func TestTreesGoPinsAreFound(t *testing.T) {
	t.Parallel()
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
	if goValue(meta[metaPins.strings["imageVersion ="]]) == "" || len(goValue(meta[metaPins.strings["imageRelease ="]])) != 8 {
		t.Errorf("%s's image version and date are not found", metadataFile)
	}
	img := readFile(t, filepath.Join(realRoot, imageFile))
	if sums := findGoPins(strings.Split(img, "\n"), "var imageSHA256 = ").sorted(); !slices.Equal(sums, []string{"amd64", "arm64"}) {
		t.Errorf("%s's sums %v; want amd64 and arm64", imageFile, sums)
	}
	if !strings.Contains(img, "/releases/%s/release-%s/ubuntu-%s-server-cloudimg-%s-root.tar.xz") {
		t.Errorf("%s's URL is not of the form that make pins reads", imageFile)
	}
	casting := readFile(t, filepath.Join(realRoot, castingFile))
	if signozImage.FindString(casting) == "" {
		t.Errorf("%s pins no SigNoz image that make pins reads", castingFile)
	}
	// No gate parses the casting. yaml fails a key that a mapping holds twice, too. The casting is one
	// document, so the second Decode finds the file's end.
	dec := yaml.NewDecoder(strings.NewReader(casting))
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		t.Errorf("%s: %v", castingFile, err)
	} else if err := dec.Decode(&doc); !errors.Is(err, io.EOF) {
		t.Errorf("%s: after its first document, got error %v; want io.EOF", castingFile, err)
	}
}
