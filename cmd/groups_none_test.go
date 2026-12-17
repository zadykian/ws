//go:build !darwin && !linux

package cmd

import "testing"

func TestNoGroupsHere(t *testing.T) {
	t.Parallel()
	if got := groups(fakeProcess()); len(got) != 0 {
		t.Errorf("groups = %d, want none", len(got))
	}
}
