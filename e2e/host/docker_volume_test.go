package host

import (
	"context"
	"regexp"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// dockerVolume checks main's Docker volume: it holds Docker's data and takes a tenth of the pool.
// A snapshot of main leaves it out (.github/workflows/README.md#the-docker-volume-case).
func dockerVolume(t *testing.T) {
	const (
		dataset  = "ws/custom/default_main-docker"
		blobs    = "/var/lib/docker/containerd/io.containerd.content.v1.content/blobs/sha256"
		snapshot = "ws-docker-check"
	)
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		e2e.Run(ctx, "incus", "snapshot", "delete", "main", snapshot)
	})
	e2e.Check(t, "main's device docker mounts its volume at Docker's data",
		devices("main", "docker", "source", "main-docker", "path", "/var/lib/docker"))
	e2e.Check(t, "the volume holds a tenth of the pool as refquota and refreservation", func(ctx context.Context) error {
		return poolShare(ctx, 10, dataset)
	})
	e2e.Check(t, "main mounts the volume at /var/lib/docker", ran(inMain("mountpoint", "-q", "/var/lib/docker")...))
	// The run pulls the image into main's store, whose blobs the next case reads.
	e2e.Must(t, "a container runs in main", func(ctx context.Context) error {
		return e2e.Cmd{Args: inMain("docker", "run", "--rm", alpine, "true"), Bound: pullBound}.Run(ctx).Exits(0)
	})
	e2e.Check(t, "the image's blobs are on the volume", holds(regexp.MustCompile(`.`), inMain("ls", blobs)...))
	snapshotLeavesOut(t, "main-docker", dataset, snapshot, "ws/containers/main")
}
