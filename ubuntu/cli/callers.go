package cli

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// caller is a socket that systemd passed, with the guest and the file that its path names.
type caller struct {
	net.Listener
	guest, file string
}

// callers reads the guest of each socket from its path, whose file is one of files. The path is the
// one proof of the caller, as each guest reaches its own directory alone. So a path of another form
// is refused.
func callers(ls []net.Listener, files ...string) ([]caller, error) {
	if len(ls) == 0 {
		return nil, errors.New("systemd passed no socket: run it from its socket unit")
	}
	var all []caller
	for _, l := range ls {
		if l == nil {
			return nil, errors.New("systemd passed a file that is no listening socket")
		}
		at := l.Addr().String()
		rest, below := strings.CutPrefix(at, handles.GuestsDir+"/")
		guest, file, _ := strings.Cut(rest, "/")
		if !below || !values.IsGuestName(guest) || !slices.Contains(files, file) {
			return nil, fmt.Errorf("the socket %q is not %s/GUEST/%s", at, handles.GuestsDir, strings.Join(files, " or "))
		}
		all = append(all, caller{l, guest, file})
	}
	return all, nil
}
