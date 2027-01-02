package sshagent

import (
	"io/fs"
	"path"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// dirMode lets root alone in: systemd opens the seals for the agent's service, which reads none itself.
const dirMode fs.FileMode = 0o700

// runDir holds the directories of the guests' sockets. The agent's socket unit makes any parent it
// lacks with its DirectoryMode, 0700 and root's, which closes the directories to a guest's id until a
// reboot.
var runDir = path.Dir(handles.GuestsDir)

// Key is one key of the host's, at Dir/Name.cred, sealed, and Dir/Name.pub.
type Key struct {
	Dir, Name string
	// Seal is the name in the seal, which systemd opens it by alone.
	Seal string
	// Comment names the key in its .pub and in its agent's list.
	Comment string
}

// GuestKey is the key that the host serves to the guest name, for its commits and its pushes.
func GuestKey(name string) Key {
	return Key{Dir: path.Join(values.SSHAgentKeyDir, "guests", name), Name: "sign", Seal: "sign-" + name, Comment: name}
}

// HostKey is the host's own key, the deploy key that fetches the secrets. The task secrets opens it
// itself, so no agent serves it.
func HostKey() Key {
	return Key{Dir: path.Join(values.SSHAgentKeyDir, "host"), Name: "deploy", Seal: "deploy", Comment: "deploy"}
}

func (k Key) cred() string { return path.Join(k.Dir, k.Name+".cred") }

func (k Key) pub() string { return path.Join(k.Dir, k.Name+".pub") }

// Keys are the host's keys, the host's own and one a guest of guests, and then the directories above
// the guests' sockets. The key of a guest that guests lacks stays.
func Keys(m effect.Machine, guests []string) []resource.Resource {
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
		rs = append(rs, keyFile{m: m, k: k})
	}
	return append(rs, file.Dir{M: m, Path: runDir, Mode: 0o755}, file.Dir{M: m, Path: handles.GuestsDir, Mode: 0o755})
}
