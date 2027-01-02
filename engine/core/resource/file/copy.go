package file

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/resource"
)

// Copy is a File whose content is that of another file on the machine, such as a program. It reads
// the source as it plans, as ws's own user and never through sudo.
type Copy struct {
	File
	// From is the source's path. An empty one, or one where nothing is, is a copy due whose change
	// fails. A plan must not fail there, as an earlier part of the setup may make the source.
	From string
}

// copied writes the copy. It prints no diff, as Diff's table for a program takes more memory than a
// machine has.
type copied struct {
	path, from string
	// write is the File's own change, nil where the source is missing.
	write resource.Change
}

func (c copied) String() string {
	return fmt.Sprintf("write %s from %s", c.path, cmp.Or(c.from, "a source that is not there yet"))
}

func (c copied) Apply(ctx context.Context) error {
	if c.write == nil {
		return errors.New("nothing is at the source: run what installs it first, then run ws again")
	}
	return c.write.Apply(ctx)
}

// Plan reads the source, and plans the File with its content.
func (c Copy) Plan(ctx context.Context) ([]resource.Change, error) {
	content, err := c.M.ReadFile(c.From)
	if errors.Is(err, fs.ErrNotExist) {
		return []resource.Change{copied{path: c.Path, from: c.From}}, nil
	}
	if err != nil {
		return nil, err
	}
	c.Content = content
	changes, err := c.File.Plan(ctx)
	for i, write := range changes {
		changes[i] = copied{path: c.Path, from: c.From, write: write}
	}
	return changes, err
}
