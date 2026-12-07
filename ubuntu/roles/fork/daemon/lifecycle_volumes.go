package daemon

import (
	"context"
	"fmt"
	"regexp"

	"github.com/zadykian/ws/ubuntu/handles"
)

// forkDocker is the name of a fork's Docker volume: no guest's name ends in a dash and digits.
var forkDocker = regexp.MustCompile(`^(.+-[0-9]+)` + regexp.QuoteMeta(handles.DockerVolume("")) + `$`)

// sweepVolumes deletes each fork's Docker volume whose fork has no instance. A create or a removal
// that failed before its hooks ran leaves one, as drop finds no fork without an instance. A failure
// is logged, and the next start tries again.
func (s *Service) sweepVolumes(ctx context.Context, tree *Tree) {
	vols, err := customVolumes(ctx, s.M)
	if err != nil {
		s.Log(fmt.Sprintf("fork: the volumes are not listed to find those of no fork: %v", err))
		return
	}
	for _, vol := range vols {
		m := forkDocker.FindStringSubmatch(vol)
		if m == nil {
			continue
		}
		if _, held := tree.Node(m[1]); held {
			continue
		}
		if _, err := incus(ctx, s.M, deleteLimit, "storage", "volume", "delete", handles.Pool, vol); err != nil {
			s.Log(fmt.Sprintf("fork: the volume %s, whose fork is gone, is not removed: %v", vol, err))
			continue
		}
		s.Log("fork: removed the volume " + vol + ", whose fork is gone")
	}
}
