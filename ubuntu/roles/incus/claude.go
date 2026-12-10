package incus

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// ClaudeVolume is the volume of claude's transcripts, memory and login of the guest g, which the
// guest and each fork of it mount. Shifted, it lets instances of different id ranges attach it.
// It has no size, as the pool bounds it, and no snapshot schedule.
func ClaudeVolume(m effect.Machine, g values.Guest) object.Object {
	return Volume(m, handles.ClaudeVolume(g.Name), "ws's claude files of "+g.Name, map[string]any{"security.shifted": "true"})
}

// claudeDevice mounts the volume vol of the pool at claude's directory. It holds no dependent key,
// so neither a snapshot of the instance nor its deletion takes the volume.
func claudeDevice(vol string) map[string]any {
	return map[string]any{"type": "disk", "pool": PoolName, "source": vol, "path": handles.ClaudeDir}
}
