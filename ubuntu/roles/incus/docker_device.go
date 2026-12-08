package incus

import "github.com/zadykian/ws/ubuntu/handles"

// DockerDevice is the instance's device that mounts the Docker volume, and DockerPath the mount.
const (
	DockerDevice = handles.DockerDevice
	DockerPath   = "/var/lib/docker"
)

// dockerDevice mounts the volume vol of the pool at Docker's data directory. It holds no
// dependent key, so a snapshot of the instance leaves the volume out.
func dockerDevice(vol string) map[string]any {
	return map[string]any{"type": "disk", "pool": PoolName, "source": vol, "path": DockerPath}
}
