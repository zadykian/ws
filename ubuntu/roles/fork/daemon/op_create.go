package daemon

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// createBound bounds a create: a removal to make room, the copy and its undo.
const createBound = 30 * time.Minute

// maxDir is the longest directory that a create keeps, as Linux's PATH_MAX.
const maxDir = 4096

// checkDir refuses a directory that is not an absolute path of maxDir bytes at most, empty for none.
// Create and exec both check by it, so that the two take the same directories.
func checkDir(dir string) error {
	if dir != "" && (!filepath.IsAbs(dir) || strings.ContainsRune(dir, 0) || len(dir) > maxDir) {
		return fail("bad-request", wire.ExitUsage, "the directory is not an absolute path of %d bytes at most", maxDir)
	}
	return nil
}

// createOp is create: a fork of the caller, which it makes stopped, or the caller's fork that holds
// the label. A label takes a name's form, as it stands where a name does, but not a fork's, so that
// no word names two forks. Create reads its own tree, so the dispatcher reads none.
func createOp() Operation {
	op := Handle(wire.OpCreate, OnSelf, nil, func(c *Call, args wire.CreateRequest) (any, error) {
		if args.Label != "" && !ValidName(args.Label) {
			return nil, fail("bad-request", wire.ExitUsage, "the label %q is not a name's form: lower case, digits and dashes, 63 at most", args.Label)
		}
		if handles.IsForkName(args.Label) {
			return nil, fail("bad-request", wire.ExitUsage, "the label %q ends in a dash and digits, the form of a fork's name, PARENT-N", args.Label)
		}
		if err := checkDir(args.Dir); err != nil {
			return nil, err
		}
		return c.Svc.Create(c.Ctx, c.Caller.Name, args.Label, args.Dir)
	})
	op.Within = createBound
	op.needsTree = false
	return op
}
