package guest

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

func TestHolds(t *testing.T) {
	t.Parallel()
	patterns := []string{"made-up-first", "made-up-second", "ws-scan-mark"}
	for _, c := range []struct {
		name, text string
		want       []int
	}{
		{"a text that holds none", "plain\n", nil},
		{"a text that holds one", "TOKEN=made-up-second\n", []int{1}},
		{"a pattern across two chunks", "0123made-up-first", []int{0}},
		{"a pattern at the end", strings.Repeat("x", 9) + "ws-scan-mark", []int{2}},
		{"each pattern it holds", "made-up-firstws-scan-mark", []int{0, 2}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := holds(strings.NewReader(c.text), patterns, 5)
			e2e.Fatal(t, err)
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestVerdict(t *testing.T) {
	t.Parallel()
	marked := []string{"control: /var/tmp/ws-scan.1", "control: /proc/7/environ", "control: journal"}
	for _, c := range []struct {
		name   string
		places []string
		want   string
	}{
		{"no value, and the mark in each reader", marked, ""},
		{"a value in a file", append(slices.Clone(marked), "value: /etc/leak"),
			"a value in 1 place(s), and the mark missed in: none"},
		{"no reader saw the mark", []string{"control: /proc/7/cmdline"},
			"a value in 0 place(s), and the mark missed in: files environments journal"},
		{"another file than the planted held the mark", []string{"control: /var/tmp/ws-scan.2", marked[1], marked[2]},
			"a value in 0 place(s), and the mark missed in: files"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := ""
			if err := verdict(c.places, "/var/tmp/ws-scan.1"); err != nil {
				got = err.Error()
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestSeeNamesNoPlaceThatHoldsAValue(t *testing.T) {
	t.Parallel()
	s := seeker{values: []string{"made-up-first"}, mark: "ws-scan-mark", seen: map[string]bool{}}
	s.see("/etc/conf", strings.NewReader("made-up-first"))
	s.see("/etc/made-up-first", strings.NewReader("ws-scan-mark"))
	want := []string{"control: a place whose name holds one", "value: /etc/conf"}
	if got := slices.Sorted(maps.Keys(s.seen)); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
