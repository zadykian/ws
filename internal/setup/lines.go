package setup

import (
	"fmt"
	"io/fs"
)

// Lines is a tree as a line for each path below it, which two listings compare by.
type Lines map[string]string

// DirLine is the line of a directory of the mode.
func DirLine(mode fs.FileMode) string { return fmt.Sprintf("d %o", mode.Perm()) }

// FileLine is the line of a regular file of the mode, whose body has the SHA-256 sum.
func FileLine(mode fs.FileMode, sum []byte) string { return fmt.Sprintf("f %o %x", mode.Perm(), sum) }

// LinkLine is the line of a link to target.
func LinkLine(target string) string { return "l " + target }

// Differ counts the paths that one tree lacks or holds otherwise than the other.
func (want Lines) Differ(have Lines) int {
	n := 0
	for p, line := range want {
		if have[p] != line {
			n++
		}
	}
	for p := range have {
		if _, ok := want[p]; !ok {
			n++
		}
	}
	return n
}

// SwapScript unpacks the tarball on its standard input into a hidden directory beside the tree,
// $1, by tar with the flags $2. The new tree then takes the old one's place by two renames. A run
// cut between them leaves the old tree aside, which the next run puts back before it unpacks.
const SwapScript = `set -e
staging=$(dirname "$1")/.$(basename "$1").staging
old=$(dirname "$1")/.$(basename "$1").old
stands() { [ -e "$1" ] || [ -L "$1" ]; }
if ! stands "$1" && stands "$old"; then
    mv -- "$old" "$1"
fi
rm -rf -- "$staging" "$old"
mkdir -m 0755 -- "$staging"
tar $2 -f - -C "$staging" || { rm -rf -- "$staging"; exit 1; }
if stands "$1"; then
    mv -- "$1" "$old"
fi
mv -- "$staging" "$1" || { ! stands "$old" || mv -- "$old" "$1"; exit 1; }
rm -rf -- "$old"`
