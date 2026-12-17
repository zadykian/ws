package mounttable

import (
	"slices"
	"testing"
)

// table is a mountinfo of a root and a mount with optional fields. Its third mount's point and
// source hold a space and a backslash, and its last line is of no known form.
const table = `22 1 0:21 / / rw,relatime shared:1 - zfs ws/containers/a rw,xattr
96 22 0:52 / /run/ws/forks/a-1 ro,nosuid master:7 shared:9 - zfs ws/containers/a-1 ro
97 22 0:53 / /mnt/a\040b\134c rw - ext4 /dev/loop\0400 rw
broken line
`

// Each line of the known form gives its point, its source, its type, its device number and its
// options, with the kernel's escapes decoded.
func TestParse(t *testing.T) {
	t.Parallel()
	got := Parse(table)
	want := []Mount{
		{Point: "/", Source: "ws/containers/a", Type: "zfs", Dev: "0:21", Options: []string{"rw", "relatime"}},
		{Point: "/run/ws/forks/a-1", Source: "ws/containers/a-1", Type: "zfs", Dev: "0:52", Options: []string{"ro", "nosuid"}},
		{Point: `/mnt/a b\c`, Source: "/dev/loop 0", Type: "ext4", Dev: "0:53", Options: []string{"rw"}},
	}
	if !slices.EqualFunc(got, want, func(a, b Mount) bool {
		return a.Point == b.Point && a.Source == b.Source && a.Type == b.Type && a.Dev == b.Dev &&
			slices.Equal(a.Options, b.Options)
	}) {
		t.Errorf("Parse = %q, want %q", got, want)
	}
}

// A point is mounted where a line names it whole, and an escape that is no octal byte stays.
func TestMounted(t *testing.T) {
	t.Parallel()
	for point, want := range map[string]bool{"/mnt/a b\\c": true, "/run/ws/forks/a-1": true, "/run/ws/forks/a": false, `/mnt/a\040b\134c`: false} {
		if got := Mounted(table, point); got != want {
			t.Errorf("Mounted(%q) = %v, want %v", point, got, want)
		}
	}
	if got := unescape(`a\9b\777\04`); got != `a\9b\777\04` {
		t.Errorf("unescape = %q, want it whole", got)
	}
}
