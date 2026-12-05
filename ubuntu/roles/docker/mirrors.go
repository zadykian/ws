// Package docker holds the docker role's Go: what its units need that mise has no part for.
package docker

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/values"
)

// CertsDir holds a directory for each registry that Docker has settings for, each with a hosts.toml.
const CertsDir = "/etc/docker/certs.d"

// HostsFile is the file of the registry upstream that containerd's image store reads on each pull.
func HostsFile(upstream string) string { return path.Join(CertsDir, upstream, "hosts.toml") }

// Hosts is the hosts.toml of a mirror. The mirror comes first, for a pull and a resolve alone. The
// upstream's own server comes after it, where the mirror fails.
func Hosts(m values.Mirror) []byte {
	return fmt.Appendf(nil, "%s\nserver = %q\n\n[host.%q]\n  capabilities = [\"pull\", \"resolve\"]\n",
		file.Header("#"), m.Server, m.Address)
}

// Mirrors write a hosts.toml for each mirror that the host's file names, and remove the one of a
// mirror that the file lacks, where ws wrote it. A file that ws did not write stays. It fails where
// the file is missing, as the host pushes it to every guest.
func Mirrors(m effect.Machine) ([]resource.Resource, error) {
	text, err := m.ReadFile(values.MirrorsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("the guest lacks %s, which the host's setup pushes: run ws ubuntu host setup", values.MirrorsFile)
	}
	if err != nil {
		return nil, err
	}
	var mirrors values.Mirrors
	if err := toml.Unmarshal(text, &mirrors); err != nil {
		return nil, fmt.Errorf("%s: %w", values.MirrorsFile, err)
	}
	rs := []resource.Resource{file.Dir{M: m, Path: CertsDir, Mode: 0o755, CreateOnly: true}}
	var listed []string
	for _, mirror := range mirrors.Mirror {
		if !values.IsMirrorName(mirror.Upstream) {
			return nil, fmt.Errorf("%s names %q, which is no registry's name", values.MirrorsFile, mirror.Upstream)
		}
		listed = append(listed, mirror.Upstream)
		rs = append(rs, file.Dir{M: m, Path: path.Dir(HostsFile(mirror.Upstream)), Mode: 0o755, CreateOnly: true},
			file.File{M: m, Path: HostsFile(mirror.Upstream), Mode: 0o644, Content: Hosts(mirror)})
	}
	names, err := m.ReadDir(CertsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, name := range names {
		if slices.Contains(listed, name) || !values.IsMirrorName(name) {
			continue
		}
		if had, err := m.ReadFile(HostsFile(name)); err == nil && file.Ours(had) {
			rs = append(rs, file.Absent{M: m, Path: HostsFile(name)})
		}
	}
	return rs, nil
}
