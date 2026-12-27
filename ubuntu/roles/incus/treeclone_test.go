package incus

import (
	"strings"
	"testing"
)

// A clone in a guest's tree holds commits that no push brings back, so the plan refuses it.
func TestAPushRefusesACloneInTheGuest(t *testing.T) {
	t.Parallel()
	m := hostTree()
	held := hostManifest()
	held[".git"], held[".git/HEAD"] = "d 755", "f 644 00"
	m.Results[listKey()] = listed(t, held)
	changes, err := Tree{M: m, Guest: "lab", Dir: "/opt/ws"}.Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "the guest lab holds a git repository in /opt/ws") {
		t.Errorf("Plan() = %v, %v, want the guest's clone refused", changes, err)
	}
}
