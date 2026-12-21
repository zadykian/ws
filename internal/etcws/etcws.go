// Package etcws names ws's one directory, /etc/ws, on both sides, and the mode of its files.
package etcws

import (
	"io/fs"
	pathpkg "path"
	"strings"
)

// Dir is the directory, and FileMode the mode of its files.
const (
	Dir                  = "/etc/ws"
	FileMode fs.FileMode = 0o644
)

// Holds tells whether p lies in /etc/ws, where root owns each file. A file elsewhere is the user's.
func Holds(p string) bool {
	return strings.HasPrefix(pathpkg.Clean(p), Dir+"/")
}
