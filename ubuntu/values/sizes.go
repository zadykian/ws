package values

import (
	"math"
	"regexp"
	"strconv"
)

// sizePattern is a whole number of up to ten digits and a binary unit, as 100GiB. Incus reads it
// for a guest's limits, and ZFS for the registry's datasets.
var sizePattern = regexp.MustCompile(`^([1-9][0-9]{0,9})(MiB|GiB|TiB)$`)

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

// validSize reports whether size is a size of that form.
func validSize(size string) bool {
	_, ok := sizeBytes(size)
	return ok
}
