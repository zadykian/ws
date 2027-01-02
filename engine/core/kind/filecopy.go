package kind

import (
	"errors"
	"fmt"
	"path"
	"reflect"
)

// checkCopy refuses each field but those a copy takes, one added to filePart later too. An empty
// source passes: a fresh Mac has no tool of mise's yet, and its whole side must still load.
func (f filePart) checkCopy() error {
	from := *f.Copy
	f.Path, f.Owner, f.Mode, f.Copy = "", "", 0, nil
	switch {
	case !reflect.ValueOf(f).IsZero():
		return errors.New("a copy takes path, owner, mode, after and when alone")
	case from != "" && !path.IsAbs(from):
		return fmt.Errorf("copy %q is not an absolute path", from)
	}
	return nil
}
