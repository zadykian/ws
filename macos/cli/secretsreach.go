package cli

import (
	"fmt"

	"github.com/zadykian/ws/macos/values"
)

// reach is how ws macos secrets add gets to a host before the tunnel is up.
type reach struct {
	// name is the server that add acts on.
	name string
	// ssh is the server ssh logs in to: the server itself, or the guest's host.
	ssh string
	// target is ssh's arguments to ssh, with the first contact's address and port where given.
	target []string
	// host is the guest's host, and empty for a host. add sets none, as it refuses a guest; a
	// guest's commands run through its host by incus exec.
	host string
}

// reachOf returns how add reaches the server s. It refuses a server whose own file is refused, and
// a guest, whose secrets its host keeps.
func reachOf(s values.Server, address string, port int) (reach, error) {
	if err := s.FileErr(); err != nil {
		return reach{}, err
	}
	if s.Conf.Host != "" {
		return reach{}, fmt.Errorf("%s is a guest of %s, whose keeper holds its secrets: run ws macos secrets add %s",
			s.Name, s.Conf.Host, s.Conf.Host)
	}
	return reach{name: s.Name, ssh: s.Name, target: sshTarget(s.Name, address, port)}, nil
}

// command returns ssh's arguments that run args at the server: in the guest by incus exec, where
// the server is one.
func (r reach) command(args ...string) []string {
	if r.host == "" {
		return append(append([]string(nil), r.target...), args...)
	}
	return append(append(append([]string(nil), r.target...), "incus", "exec", r.name, "--"), args...)
}
