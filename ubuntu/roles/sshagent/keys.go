package sshagent

import (
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/values"
)

// dirMode lets root in, and tss through to read a key in the TPM's form. tss is the group of
// /dev/tpmrm0, which ssh-tpm-agent joins.
const dirMode fs.FileMode = 0o750

// A form is how the host holds a key: in its TPM, or sealed by its key where it has none.
type form struct {
	suffix string
	mode   fs.FileMode
}

var (
	inTPM  = form{suffix: ".tpm", mode: 0o640}
	sealed = form{suffix: ".cred", mode: 0o600}
)

// Key is one key of the host's, at Dir/Name with its form's suffix and .pub, which Service serves.
type Key struct {
	Dir, Name string
	// Comment names the key in its .pub and in its agent's list.
	Comment string
	Service string
}

// GuestKey is the key that the host serves to the guest name, for its commits and its pushes.
func GuestKey(name string) Key {
	return Key{Dir: path.Join(values.SSHAgentKeyDir, "guests", name), Name: "sign", Comment: name,
		Service: "ws-ssh-agent@" + name + ".service"}
}

// HostKey is the host's own key, the deploy key that fetches the secrets.
func HostKey() Key {
	return Key{Dir: path.Join(values.SSHAgentKeyDir, "host"), Name: "deploy", Comment: "deploy",
		Service: "ws-ssh-agent-host.service"}
}

func (k Key) path(f form) string { return path.Join(k.Dir, k.Name+f.suffix) }

func (k Key) pub() string { return path.Join(k.Dir, k.Name+".pub") }

// Keys are the host's keys, the host's own and one a guest of guests, in the form that the TPM
// picks, and then their agents' sockets.
func Keys(m effect.Machine, u effect.Units, guests []string) ([]resource.Resource, error) {
	f, other := sealed, inTPM
	if kind.HasTPM(m) {
		f, other = inTPM, sealed
	}
	gid, err := tssGID(m)
	if err != nil {
		return nil, err
	}
	dir := func(p string) resource.Resource { return file.Dir{M: m, Path: p, Mode: dirMode, GID: gid} }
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
		rs = append(rs, keyFile{m: m, u: u, k: k, f: f, other: other, gid: gid})
	}
	ss, err := sockets(m, u, f, keys, guests)
	return append(rs, ss...), err
}

// tssGID is the id of the group tss, which tpm2-tools' tpm-udev makes, from /etc/group.
func tssGID(m effect.Machine) (int, error) {
	text, err := m.ReadFile("/etc/group")
	if err != nil {
		return 0, err
	}
	for line := range strings.Lines(string(text)) {
		if f := strings.Split(strings.TrimSpace(line), ":"); len(f) >= 3 && f[0] == "tss" {
			return strconv.Atoi(f[2])
		}
	}
	return 0, errors.New("the group tss is missing from /etc/group: the sshagent role's packages make it")
}
