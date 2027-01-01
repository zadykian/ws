package sshagent

import (
	"io/fs"
	"path"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/values"
)

// dirMode lets root alone in: systemd opens a seal for an agent's service, which reads none itself.
const dirMode fs.FileMode = 0o700

// Key is one key of the host's, at Dir/Name.cred, sealed, and Dir/Name.pub.
type Key struct {
	Dir, Name string
	// Seal is the name in the seal, which systemd opens it by alone.
	Seal string
	// Comment names the key in its .pub and in its agent's list.
	Comment string
	// Service is the agent that serves the key, empty for a key that none serves.
	Service string
}

// GuestKey is the key that the host serves to the guest name, for its commits and its pushes.
func GuestKey(name string) Key {
	return Key{Dir: path.Join(values.SSHAgentKeyDir, "guests", name), Name: "sign", Seal: "sign-" + name, Comment: name,
		Service: Sockets.Service(name)}
}

// HostKey is the host's own key, the deploy key that fetches the secrets. The task secrets opens it
// itself, so no agent serves it.
func HostKey() Key {
	return Key{Dir: path.Join(values.SSHAgentKeyDir, "host"), Name: "deploy", Seal: "deploy", Comment: "deploy"}
}

func (k Key) cred() string { return path.Join(k.Dir, k.Name+".cred") }

func (k Key) pub() string { return path.Join(k.Dir, k.Name+".pub") }

// Keys are the host's keys, the host's own and one a guest of guests, and then the guests' agents'
// sockets.
func Keys(m effect.Machine, u effect.Units, guests []string) ([]resource.Resource, error) {
	dir := func(p string) resource.Resource { return file.Dir{M: m, Path: p, Mode: dirMode} }
	guestsDir := path.Join(values.SSHAgentKeyDir, "guests")
	// /var/lib/ws is another unit's too, so a run only makes it, as Dir needs its parent.
	rs := []resource.Resource{file.Dir{M: m, Path: path.Dir(values.SSHAgentKeyDir), Mode: 0o755, CreateOnly: true},
		dir(values.SSHAgentKeyDir), dir(guestsDir), dir(HostKey().Dir)}
	keys := []Key{HostKey()}
	for _, g := range guests {
		keys = append(keys, GuestKey(g))
		rs = append(rs, dir(GuestKey(g).Dir))
	}
	for _, k := range keys {
		rs = append(rs, keyFile{m: m, u: u, k: k})
	}
	ss, err := sockets(m, u, guests)
	return append(rs, ss...), err
}
