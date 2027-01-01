package values

import "fmt"

// Sibling is a server that another server's values are checked against for a clash.
type Sibling struct {
	Name, File string
	Conf       Conf
}

// refuseSibling words the refusal of the server called name, whose file is unreadable or refused
// for cause. The way out is to fix the file, or to remove the server where remove takes it. A run
// and a dry run refuse in these words.
func refuseSibling(name string, cause error, removable bool) error {
	hint := "fix its file"
	if removable {
		hint += ", or ws macos servers remove " + name
	}
	return fmt.Errorf("server %s: %w: %s", name, cause, hint)
}
