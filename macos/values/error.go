package values

import "fmt"

// Error is a refusal of values.yml: of the line Line, or of the file as a whole where Line is 0.
type Error struct {
	Line int
	// Key is the refused line's key. A line that is no pair has none, and leaves its whole file
	// unread. Keys that do not go together have none either.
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
