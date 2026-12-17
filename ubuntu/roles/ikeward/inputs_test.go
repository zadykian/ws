package ikeward

import (
	"slices"
	"testing"
)

func TestArgsNameTheSswanAndEachDomainAndFloor(t *testing.T) {
	t.Parallel()
	got := Args("/run/p/lab.sswan", "10.0.0.53", []string{"corp.example", "lab.example"},
		[]string{"10.0.0.0/8", "172.16.0.0/12"})
	want := []string{"install", "--sswan", "/run/p/lab.sswan", "--dns", "10.0.0.53",
		"--domain=corp.example", "--domain=lab.example", "--floor=10.0.0.0/8", "--floor=172.16.0.0/12"}
	if !slices.Equal(got, want) {
		t.Errorf("Args = %q, want %q", got, want)
	}
}
