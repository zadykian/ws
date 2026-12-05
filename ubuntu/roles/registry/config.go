package registry

import (
	"fmt"
	"path"

	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// ConfigDir holds each mirror's config, UPSTREAM.yml, and the file that names the mirrors for the
// guests (values.MirrorsFile).
const ConfigDir = "/etc/ws/registry"

// ttl is how long a mirror keeps a blob or a manifest that no pull has touched.
const ttl = "168h"

// ConfigFile is the config of the mirror of upstream.
func ConfigFile(upstream string) string { return path.Join(ConfigDir, upstream+".yml") }

// Config returns the config of the Nth mirror, counted from 1, of upstream. The mirror is a proxy on
// the host's loopback that fetches from the upstream's registry, with its data below the mounted
// dataset. It names no credential, so a private image is never in the mirror. Deletes are on for the
// expiry, which removes what the ttl ages out. Traces stay off, as the program would send them to a
// collector that is not there. The debug server answers on the host's loopback alone.
func Config(upstream string, n int) []byte {
	return fmt.Appendf(nil, `%s
version: 0.1
storage:
  filesystem:
    rootdirectory: %s
  delete:
    enabled: true
http:
  addr: %s
  debug:
    addr: %s
health:
  storagedriver:
    enabled: true
    interval: 10s
    threshold: 3
proxy:
  remoteurl: %s
  ttl: %s
`, file.Header("#"), path.Join(MirrorsMount, upstream), handles.MirrorAddr(n), handles.MirrorDebugAddr(n), values.Remote(upstream), ttl)
}
