package incus

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// GuestVolume is a custom volume that each listed guest mounts.
type GuestVolume struct {
	// Name gives the volume's name from the listed guest's.
	Name func(guest string) string
	// Device is the instance's device that mounts the volume, and Path where.
	Device, Path string
	// Words is what a line to a person calls the volume.
	Words string
	// Shared says that each fork of the guest mounts the volume too. The volume is then shifted, as
	// instances of different id ranges attach it.
	Shared bool
	// data is what the volume holds, as its description says it.
	data string
	// size gives the volume's quota, which the pool reserves as it does a guest's disk. A nil leaves
	// the volume to the pool's own bound.
	size func(g values.Guest) values.Size
}

// GuestVolumes returns every volume of a listed guest, in the order of their creation and removal.
func GuestVolumes() []GuestVolume {
	return []GuestVolume{
		{Name: handles.DockerVolume, Device: handles.DockerDevice, Path: "/var/lib/docker", Words: "Docker volume",
			data: "Docker data", size: func(g values.Guest) values.Size { return g.Docker }},
		{Name: handles.ClaudeVolume, Device: handles.ClaudeDevice, Path: handles.ClaudeDir, Words: "claude volume", Shared: true,
			data: "claude files"},
		{Name: handles.HistoryVolume, Device: handles.HistoryDevice, Path: handles.HistoryDir, Words: "history volume", Shared: true,
			data: "shell history"},
	}
}

// Object is the volume of the guest g in Incus. It takes no daily snapshot, so a schedule that
// something else set is dropped.
func (v GuestVolume) Object(m effect.Machine, g values.Guest) object.Object {
	config := map[string]any{"snapshots.schedule": nil}
	if v.Shared {
		config["security.shifted"] = "true"
	}
	if v.size != nil {
		config["size"] = string(v.size(g))
	}
	return object.Object{M: m, Kind: volumeKind, Name: v.Name(g.Name),
		Want: map[string]any{"description": "ws's " + v.data + " of " + g.Name, "config": config}}
}

// mount is the device that mounts the volume in the instance of guest. It holds no dependent key,
// so neither a snapshot of the instance nor its deletion takes the volume.
func (v GuestVolume) mount(guest string) map[string]any {
	return map[string]any{"type": "disk", "pool": PoolName, "source": v.Name(guest), "path": v.Path}
}
