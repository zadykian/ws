package daemon

import "testing"

// A create that goes well leaves the fork's directory, root's with its id as the group, and its
// listener.
func TestCreateListensForTheFork(t *testing.T) {
	svc, m, f := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	if m.Dirs[forkDir(svc)] != 0o710 || m.Owners[forkDir(svc)] != [2]int{0, 900007} {
		t.Errorf("the directory is %o, %v", m.Dirs[forkDir(svc)], m.Owners[forkDir(svc)])
	}
	if _, ok := f.paths[forkDir(svc)+"/fork.sock"]; !ok {
		t.Errorf("listeners %v, want the fork's", f.paths)
	}
}
