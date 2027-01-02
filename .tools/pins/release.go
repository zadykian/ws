package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The Go files that pin mise's release and the guests' image, and the casting that pins SigNoz.
const (
	miseFile     = "internal/setup/mise.go"
	metadataFile = "ubuntu/roles/incus/metadata.go"
	imageFile    = "ubuntu/roles/incus/image.go"
	castingFile  = "ubuntu/roles/signoz/casting.yaml"
)

var (
	goStringLine = regexp.MustCompile(`^\s*(Version:|imageVersion =|imageRelease =)\s*"([^"]*)"`)
	goSumLine    = regexp.MustCompile(`^\s*"([a-z0-9-]+)":\s*"([0-9a-f]{64})",\s*$`)
	releaseDir   = regexp.MustCompile(`href="release-([0-9]{8})/"`)
	sumsFileLine = regexp.MustCompile(`^([0-9a-f]{64}) [ *](\S+)$`)
	signozImage  = regexp.MustCompile(`signoz/signoz:v([^@\s]+)@sha256:`)
)

// goPins are the indexes of the lines of a Go file that pin. strings holds those of the strings by
// their key, as imageRelease =. sums holds those of a map literal's sums by key, as linux-x64.
type goPins struct {
	strings map[string]int
	sums    map[string]int
}

// sorted returns the keys of the sums in order.
func (p goPins) sorted() []string {
	keys := make([]string, 0, len(p.sums))
	for k := range p.sums {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// findGoPins finds the pins of a Go file's lines. The sums are those of the map literal that opens
// on a line starting with block, and none where block is empty.
func findGoPins(lines []string, block string) goPins {
	p := goPins{strings: map[string]int{}, sums: map[string]int{}}
	in := false
	for i, line := range lines {
		if m := goStringLine.FindStringSubmatch(line); m != nil {
			p.strings[m[1]] = i
		}
		switch {
		case block != "" && strings.HasPrefix(line, block):
			in = true
		case in && strings.HasPrefix(line, "}"):
			in = false
		case in:
			if m := goSumLine.FindStringSubmatch(line); m != nil {
				p.sums[m[1]] = i
			}
		}
	}
	return p
}

// goValue returns the quoted string or sum of a line that findGoPins found.
func goValue(line string) string {
	if m := goSumLine.FindStringSubmatch(line); m != nil {
		return m[2]
	}
	return goStringLine.FindStringSubmatch(line)[2]
}

// setValue replaces the quoted value of a line that findGoPins found.
func setValue(lines []string, i int, value string) {
	lines[i] = strings.Replace(lines[i], fmt.Sprintf("%q", goValue(lines[i])), fmt.Sprintf("%q", value), 1)
}

func (t *tree) readLines(file string) ([]string, error) {
	text, err := os.ReadFile(filepath.Join(t.root, file)) //nolint:gosec // one of the tree's files that pin
	if err != nil {
		return nil, err
	}
	return strings.Split(string(text), "\n"), nil
}

func (t *tree) writeLines(file string, lines []string) error {
	return os.WriteFile(filepath.Join(t.root, file), []byte(strings.Join(lines, "\n")), 0o644) //nolint:gosec // a file of the tree, which git keeps at 0644
}

// miseRelease bumps the mise that ws installs to its latest release, with the sum of each target's
// .tar.zst, GitHub's digests. A release that does not fit the pin changes nothing in the file.
func (t *tree) miseRelease(ctx context.Context) error {
	lines, err := t.readLines(miseFile)
	if err != nil {
		return err
	}
	pins := findGoPins(lines, "var PinnedMise = ")
	at, ok := pins.strings["Version:"]
	if !ok || len(pins.sums) == 0 {
		return fmt.Errorf("%s holds no PinnedMise of a version and sums", miseFile)
	}
	rel, err := t.gh.latest(ctx, "jdx/mise")
	if err != nil {
		return err
	}
	old := goValue(lines[at])
	version, err := versionOf(rel.Tag, "v{version}")
	if t.r.keeps("mise", old, err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("mise: %w", err)
	}
	if !t.r.ahead("mise", old, version) {
		return nil
	}
	for _, target := range pins.sorted() {
		i := pins.sums[target]
		sum, err := t.gh.sum(ctx, "jdx/mise", rel, fmt.Sprintf("mise-v%s-%s.tar.zst", version, target))
		if t.r.keeps("mise", old, err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("mise: %w", err)
		}
		setValue(lines, i, sum)
	}
	setValue(lines, at, version)
	t.r.moves = append(t.r.moves, move{id: "mise", old: old, new: version})
	return t.writeLines(miseFile, lines)
}

// image bumps the guests' image to the newest dated release of its Ubuntu version, with each
// architecture's sum from the release's SHA256SUMS.
func (t *tree) image(ctx context.Context) error {
	meta, err := t.readLines(metadataFile)
	if err != nil {
		return err
	}
	img, err := t.readLines(imageFile)
	if err != nil {
		return err
	}
	metaPins, imgPins := findGoPins(meta, ""), findGoPins(img, "var imageSHA256 = ")
	versionAt, ok1 := metaPins.strings["imageVersion ="]
	releaseAt, ok2 := metaPins.strings["imageRelease ="]
	if !ok1 || !ok2 || len(imgPins.sums) == 0 {
		return fmt.Errorf("%s and %s hold no image of a version, a date and sums", metadataFile, imageFile)
	}
	version, old := goValue(meta[versionAt]), goValue(meta[releaseAt])
	index, err := t.gh.get(ctx, fmt.Sprintf("%s/%s/", t.images, version))
	if err != nil {
		return err
	}
	newest := old
	for _, m := range releaseDir.FindAllStringSubmatch(string(index), -1) {
		newest = max(newest, m[1])
	}
	if newest == old {
		return nil
	}
	list, err := t.gh.get(ctx, fmt.Sprintf("%s/%s/release-%s/SHA256SUMS", t.images, version, newest))
	if err != nil {
		return err
	}
	sums := map[string]string{}
	for _, line := range strings.Split(string(list), "\n") {
		if m := sumsFileLine.FindStringSubmatch(line); m != nil {
			sums[m[2]] = m[1]
		}
	}
	for _, arch := range imgPins.sorted() {
		i := imgPins.sums[arch]
		name := fmt.Sprintf("ubuntu-%s-server-cloudimg-%s-root.tar.xz", version, arch)
		sum, ok := sums[name]
		if !ok {
			return fmt.Errorf("the SHA256SUMS of Ubuntu %s's release %s lists no %s", version, newest, name)
		}
		setValue(img, i, sum)
	}
	setValue(meta, releaseAt, newest)
	t.r.moves = append(t.r.moves, move{id: "incus/image", old: old, new: newest})
	if err := t.writeLines(imageFile, img); err != nil {
		return err
	}
	return t.writeLines(metadataFile, meta)
}

// signoz notes a newer SigNoz in the body, and edits nothing, as its compose files are forged
// from the casting, and its dashboards want a refresh by hand.
func (t *tree) signoz(ctx context.Context) error {
	text, err := os.ReadFile(filepath.Join(t.root, castingFile))
	if err != nil {
		return err
	}
	m := signozImage.FindSubmatch(text)
	if m == nil {
		return fmt.Errorf("%s pins no signoz/signoz:vVERSION@sha256", castingFile)
	}
	rel, err := t.gh.latest(ctx, "SigNoz/signoz")
	if err != nil {
		return err
	}
	old := string(m[1])
	version, err := versionOf(rel.Tag, "v{version}")
	if t.r.keeps("SigNoz", old, err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("SigNoz: %w", err)
	}
	if version != old {
		t.r.notes = append(t.r.notes, fmt.Sprintf("SigNoz: %s is out; the casting pins %s.", version, old))
	}
	return nil
}
