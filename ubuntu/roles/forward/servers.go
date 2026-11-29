package forward

import (
	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/roles/forward/daemon"
)

// ServersFile names each of git's other servers that the VPN's guest reaches through its
// forwarder, by URL, key and username. It holds no token, so that a guest's git may read it.
const ServersFile = "/etc/ws/forward/git-servers.toml"

// serversFile is ServersFile's form.
type serversFile struct {
	Server []serverLine `toml:"server"`
}

type serverLine struct {
	URL      string `toml:"url"`
	Key      string `toml:"key"`
	Username string `toml:"username"`
}

// Servers is ServersFile from tokens, WS_GIT_TOKENS's TOML, where held is true: the run of the
// secrets task. Empty tokens remove it, and a run without the task keeps it.
func Servers(m effect.Machine, tokens string, held bool) ([]resource.Resource, error) {
	switch {
	case !held:
		return nil, nil
	case tokens == "":
		return []resource.Resource{file.Absent{M: m, Path: ServersFile}}, nil
	}
	servers, err := daemon.ParseServers([]byte(tokens))
	if err != nil {
		return nil, err
	}
	var f serversFile
	for _, s := range servers {
		f.Server = append(f.Server, serverLine{URL: s.URL.String(), Key: s.Key, Username: s.Username})
	}
	text, err := toml.Marshal(f)
	if err != nil {
		return nil, err
	}
	content := append([]byte(file.Header("#")+"\n"), text...)
	return []resource.Resource{file.File{M: m, Path: ServersFile, Mode: 0o644, Content: content}}, nil
}
