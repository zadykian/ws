package incus

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// ClaudeVolume is the volume of claude's transcripts, memory and login of the guest g, which the
// guest and each fork of it mount.
func ClaudeVolume(m effect.Machine, g values.Guest) object.Object {
	return sharedVolume(m, handles.ClaudeVolume(g.Name), "ws's claude files of "+g.Name)
}

// HistoryVolume is the volume of the shell's history of the guest g, which the guest and each fork
// of it mount.
func HistoryVolume(m effect.Machine, g values.Guest) object.Object {
	return sharedVolume(m, handles.HistoryVolume(g.Name), "ws's shell history of "+g.Name)
}

// sharedVolume is a volume that a guest and its forks share. Shifted, it lets instances of
// different id ranges attach it. It has no size, as the pool bounds it, and no snapshot schedule.
func sharedVolume(m effect.Machine, name, what string) object.Object {
	return Volume(m, name, what, map[string]any{"security.shifted": "true"})
}

// sharedDevice mounts the volume vol of the pool at path. It holds no dependent key, so neither a
// snapshot of the instance nor its deletion takes the volume.
func sharedDevice(vol, path string) map[string]any {
	return map[string]any{"type": "disk", "pool": PoolName, "source": vol, "path": path}
}
