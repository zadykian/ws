package cli

import (
	"strings"
	"testing"
)

// TestInstallersNeedCountsWholeClusters bounds what FAT32 takes: 32 MiB of its own, and a cluster of
// 64 KiB at least for each file and directory.
func TestInstallersNeedCountsWholeClusters(t *testing.T) {
	t.Parallel()
	files, err := parseMtree(isoMtree)
	if err != nil {
		t.Fatal(err)
	}
	// Four directories, a file of 15 clusters, one of a cluster, and an empty one, which takes none.
	if got, want := files.need(), int64(32<<20+(4+15+1)*(64<<10)); got != want {
		t.Errorf("need = %d, want %d", got, want)
	}
}

func TestParseMtreeRefusesWhatItCannotCompare(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"#mtree\n. type=dir\n":                                   "bsdtar lists no file",
		"./a type=file size=2\n":                                 "no size and SHA-256 of a",
		"./a type=file sha256digest=" + sumA + "\n":              "no size and SHA-256 of a",
		"./a type=fifo\n":                                        `a is no file, directory or symlink: "fifo"`,
		"./a\\040b type=file size=x sha256digest=" + sumA + "\n": "no size and SHA-256 of a b",
	} {
		if _, err := parseMtree(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", text, err, want)
		}
	}
}
