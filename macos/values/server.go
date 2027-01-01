package values

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/zadykian/ws/engine/core/effect"
)

// ServerPath returns the path of the server called name's file in dir, the servers' directory.
func ServerPath(dir, name string) string {
	return path.Join(dir, name, "values.yml")
}

// readLines reads the file at file, with the refusals of its lines apart from the read's error.
func readLines(m effect.Machine, file string) (Conf, []Error, error) {
	text, err := m.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Conf{}, nil, fmt.Errorf("%s is missing: macos/values/README.md says what goes in it", file)
	}
	if err != nil {
		return Conf{}, nil, err
	}
	c, errs := Lines(string(text))
	return c, errs, nil
}

// inFile joins errs, each in the words of the file named file.
func inFile(file string, errs []Error) error {
	var all []error
	for _, e := range errs {
		all = append(all, errors.New(e.In(file)))
	}
	return errors.Join(all...)
}
