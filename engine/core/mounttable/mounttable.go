// Package mounttable reads the kernel's table of mounts, as /proc/PID/mountinfo writes it, so that
// each role that asks what is mounted where reads it alike.
package mounttable

import (
	"slices"
	"strconv"
	"strings"
)

// Mount is a line of the table: the mount point, its own options, the source and the filesystem's
// type. Dev is the device number, "MAJ:MIN", by which lsblk and LVM name the device too.
type Mount struct {
	Point, Source, Type, Dev string
	Options                  []string
}

// Parse returns the table's mounts. Each line is its ids, the device number, root, mount point and
// options, optional fields up to a lone "-", then the type, the source and the superblock's
// options. A line of another form is left out.
func Parse(table string) []Mount {
	var out []Mount
	for line := range strings.Lines(table) {
		f := strings.Fields(line)
		sep := slices.Index(f, "-")
		if sep < 6 || len(f) < sep+3 {
			continue
		}
		out = append(out, Mount{Point: unescape(f[4]), Source: unescape(f[sep+2]), Type: f[sep+1], Dev: f[2],
			Options: strings.Split(f[5], ",")})
	}
	return out
}

// Mounted reports whether the table holds a mount at point.
func Mounted(table, point string) bool {
	return slices.ContainsFunc(Parse(table), func(m Mount) bool { return m.Point == point })
}

// unescape decodes the octal escapes, as \040, that the kernel writes for a space, a tab, a
// newline or a backslash, which would otherwise split a line's fields.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
