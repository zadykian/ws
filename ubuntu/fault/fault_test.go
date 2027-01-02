package fault_test

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/fault"
)

// The file holds each subject once, in the check's order, and keeps printable ASCII alone, as a
// failed unit's name is the guest's word.
func TestWriteKeepsEachSubjectOnce(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/run/ws/doctor/guests"] = []byte("old\n")
	faults := []fault.Fault{
		{Subject: "main: no answer", Text: "a"}, {Subject: "lab: a\nb\x1b[2J\u202e\u00e9.service failed", Text: "b"},
		{Subject: "main: no answer", Text: "c"}, {Text: "d"},
	}
	if err := fault.Write(m, "guests", faults); err != nil {
		t.Fatal(err)
	}
	if got, want := string(m.Files["/run/ws/doctor/guests"]), "main: no answer\nlab: ab[2J.service failed\n"; got != want {
		t.Errorf("the file holds %q, want %q", got, want)
	}
	for _, dir := range []string{"/run/ws", "/run/ws/doctor"} {
		if m.Dirs[dir] != 0o755 {
			t.Errorf("%s has mode %o, want 755", dir, m.Dirs[dir])
		}
	}
}
