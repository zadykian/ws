package gitproxy

import (
	"path"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/roles/gitproxy/daemon"
	"github.com/zadykian/ws/ubuntu/values"
)

// Servers is values.GitServersFile from tokens, WS_GIT_TOKENS's TOML, where held is true: the run of the
// secrets task. Empty tokens remove it, and a run without the task keeps it. Its directory comes
// first, as no other unit makes it.
func Servers(m effect.Machine, tokens string, held bool) ([]resource.Resource, error) {
	switch {
	case !held:
		return nil, nil
	case tokens == "":
		return []resource.Resource{file.Absent{M: m, Path: values.GitServersFile}}, nil
	}
	servers, err := daemon.ParseServers([]byte(tokens))
	if err != nil {
		return nil, err
	}
	var f values.GitServers
	for _, s := range servers {
		f.Server = append(f.Server, values.GitServer{URL: s.URL.String(), Key: s.Key, Username: s.Username})
	}
	text, err := toml.Marshal(f)
	if err != nil {
		return nil, err
	}
	content := append([]byte(file.Header("#")+"\n"), text...)
	return []resource.Resource{
		file.Dir{M: m, Path: path.Dir(values.GitServersFile), Mode: 0o755, CreateOnly: true},
		file.File{M: m, Path: values.GitServersFile, Mode: 0o644, Content: content},
	}, nil
}
