package values

import (
	"strings"
	"testing"
)

func TestAssignments(t *testing.T) {
	t.Parallel()
	got := Conf{Slot: "O'Neil $(x)", PublicAddress: "r.example"}.Assignments()
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != len(keys) {
		t.Fatalf("%d lines, want %d: %q", len(lines), len(keys), got)
	}
	for _, want := range []string{"WS_PUBLIC_ADDRESS='r.example'", "WS_PUBLIC_SSH_PORT=''", `WS_SLOT='O'\''Neil $(x)'`} {
		if !strings.Contains(got+"\n", want+"\n") {
			t.Errorf("no line %s in %q", want, got)
		}
	}
}
