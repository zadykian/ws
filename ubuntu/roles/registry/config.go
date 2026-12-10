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

// health is the check of its storage that each registry's config holds, the mirrors' and the build
// cache's alike.
const health = `health:
  storagedriver:
    enabled: true
    interval: 10s
    threshold: 3
`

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
%sproxy:
  remoteurl: %s
  ttl: %s
`, file.Header("#"), path.Join(MirrorsMount, upstream), handles.MirrorAddr(n), handles.MirrorDebugAddr(n), health, values.Remote(upstream), ttl)
}

// CacheName is the build cache's instance: its config is ConfigFile(CacheName) and its unit
// Service(CacheName). No upstream is named so, as a mirror's name holds a dot.
const CacheName = "cache"

// CacheConfig returns the config of the build cache: a registry on the host's loopback that takes a
// push, as it has no proxy. Its data is the mount's root. Deletes stay off, as BuildKit's cache
// needs none, and the wipe empties the registry whole.
func CacheConfig() []byte {
	return fmt.Appendf(nil, `%s
version: 0.1
storage:
  filesystem:
    rootdirectory: %s
  delete:
    enabled: false
http:
  addr: %s
  debug:
    addr: %s
%s`, file.Header("#"), CacheMount, handles.CacheAddr, handles.CacheDebugAddr, health)
}
