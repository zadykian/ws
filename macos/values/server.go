package values

import (
	"errors"
	"path"
)

// ServerPath returns the path of the server called name's file in dir, the servers' directory.
func ServerPath(dir, name string) string {
	return path.Join(dir, name, "values.yml")
}

// inFile joins errs, each in the words of the file named file.
func inFile(file string, errs []Error) error {
	var all []error
	for _, e := range errs {
		all = append(all, errors.New(e.In(file)))
	}
	return errors.Join(all...)
}
