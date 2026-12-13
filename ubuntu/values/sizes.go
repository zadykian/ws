package values

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
)

var (
	// sizePattern is a whole number of up to ten digits and a binary unit, as 100GiB. Incus reads it
	// for a guest's limits, and ZFS for the registry's datasets.
	sizePattern = regexp.MustCompile(`^([1-9][0-9]{0,9})(MiB|GiB|TiB)$`)
	// sharePattern is a whole percent of the pool, 1 to 100, as 25%.
	sharePattern = regexp.MustCompile(`^([1-9][0-9]?|100)%$`)
)

// mib is a MiB in bytes, the unit that a share resolves to.
const mib = 1 << 20

// Size is a disk's or a dataset's size: bytes, as 100GiB, or a share of the pool, as 25%. A unit
// resolves a share from the pool's size as it applies, so the parse knows its bytes alone.
type Size string

// Share returns the size's percent of the pool, and false where the size is bytes.
func (s Size) Share() (int, bool) {
	m := sharePattern.FindStringSubmatch(string(s))
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	return n, true
}

// valid reports whether the size is bytes that fit int64 or a share.
func (s Size) valid() bool {
	_, share := s.Share()
	return share || validSize(string(s))
}

// Bytes returns the size in bytes, a share's of pool down to a whole MiB. A size that the parse
// refuses gives 0.
func (s Size) Bytes(pool int64) int64 {
	if n, ok := s.Share(); ok {
		return pool * int64(n) / 100 / mib * mib
	}
	n, _ := sizeBytes(string(s))
	return n
}

// text returns the size as Incus and ZFS take it: a share as its whole MiB of pool, and bytes as
// written. A host that writes bytes then plans nothing new.
func (s Size) text(pool int64) Size {
	if _, ok := s.Share(); ok {
		return Size(fmt.Sprintf("%dMiB", s.Bytes(pool)/mib))
	}
	return s
}

// sizeBytes returns a size in bytes, and whether the size fits the form and int64.
func sizeBytes(size string) (int64, bool) {
	m := sizePattern.FindStringSubmatch(size)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	shift := map[string]int{"MiB": 20, "GiB": 30, "TiB": 40}[m[2]]
	if n > math.MaxInt64>>shift {
		return 0, false
	}
	return n << shift, true
}

func validSize(size string) bool {
	_, ok := sizeBytes(size)
	return ok
}
