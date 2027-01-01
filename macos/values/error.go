package values

import "fmt"

// Error is a refusal of values.yml, with the line where yaml names one, else 0.
type Error struct {
	Line int
	// Key is the key refused or missing. A refusal that leaves the file's slot unknown has none or
	// WS_SLOT, and a clash has none.
	Key string
	Msg string
}

// In returns the error as a message on the file named file.
func (e Error) In(file string) string {
	if e.Line == 0 {
		return fmt.Sprintf("%s: %s", file, e.Msg)
	}
	return fmt.Sprintf("%s, line %d: %s", file, e.Line, e.Msg)
}
