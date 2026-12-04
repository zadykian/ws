package client

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// List asks the service at socket for the caller's forks.
func List(ctx context.Context, socket string) ([]wire.Entry, error) {
	var reply wire.ListReply
	if err := Call(ctx, socket, wire.OpList, nil, &reply, nil); err != nil {
		return nil, err
	}
	return reply.Forks, nil
}

// PrintList writes the forks to w, a line each: the name, the parent, the label, the state and the
// first directory. A dash stands for an empty field. It writes nothing for no fork.
func PrintList(w io.Writer, forks []wire.Entry) error {
	if len(forks) == 0 {
		return nil
	}
	t := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	for _, f := range forks {
		_, _ = fmt.Fprintf(t, "%s\t%s\t%s\t%s\t%s\n", f.Name, f.Parent, dash(plain(f.Label)), f.State, dash(plain(f.Dir)))
	}
	return t.Flush()
}

// plain replaces each control character of s with ?. A guest chose the label and the directory, and
// the host's root reads them on a terminal, where an escape or a newline would forge a line.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}

// dash returns s, or a dash where s is empty.
func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// Reload asks the service at socket to read the limits again and attach each guest that has a
// directory. With check it changes nothing.
func Reload(ctx context.Context, socket string, check bool) (wire.ReloadReply, error) {
	var reply wire.ReloadReply
	err := Call(ctx, socket, wire.OpReload, wire.ReloadRequest{Check: check}, &reply, nil)
	return reply, err
}
