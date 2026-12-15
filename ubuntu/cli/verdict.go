package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/zadykian/ws/engine"
)

// verdict prints a check's problems, a line each, and exits 1 where any stands. With none it prints
// pass. The doctor runs the check and discards its output, so a person runs it to read the lines.
func verdict(w io.Writer, problems []string, pass string) error {
	if len(problems) == 0 {
		_, err := fmt.Fprintln(w, pass)
		return err
	}
	if _, err := fmt.Fprintln(w, strings.Join(problems, "\n")); err != nil {
		return err
	}
	return engine.ExitStatus{Code: 1}
}
