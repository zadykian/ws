package swap

import (
	"slices"
	"strings"
	"testing"
)

func TestGuard(t *testing.T) {
	conf8 := confText(8192)
	for _, tt := range []struct {
		name, want string
		s          swapState
	}{
		{"memory with exactly the room", "", swapState{WantMiB: 8192, Conf: conf8,
			Areas: []area{{"/swap.img", true, 512}}, AvailKiB: 1024}},
		{"the installer's file holds too much", "swapping off /swap.img brings back 1 MiB in all, and memory has 1 MiB available",
			swapState{WantMiB: 8192, Conf: conf8, Areas: []area{{"/swap.img", true, 1024}}, AvailKiB: 1024}},
		{"a partition holds too much", "swapping off /dev/sda2 brings back 4 MiB in all",
			swapState{WantMiB: 8192, Conf: conf8, Areas: []area{{"/dev/sda2", false, 4096}}, AvailKiB: 4096}},
		{"zram of the right size stays", "", swapState{WantMiB: 8192, Conf: conf8,
			Areas: []area{{zramDev, false, 1 << 30}}, AvailKiB: 1}},
		{"zram of another size is made again", "swapping off /dev/zram0 brings back 4 MiB in all",
			swapState{WantMiB: 4096, DiskBytes: 8192 << 20, Areas: []area{{zramDev, false, 4096}}, AvailKiB: 4096}},
		{"zram at size 0 goes", "swapping off /dev/zram0 brings back 4 MiB in all",
			swapState{Conf: confText(0), Areas: []area{{zramDev, false, 4096}}, AvailKiB: 4096}},
		{"areas that fit alone do not together", "swapping off /dev/sdb2 brings back 6 MiB in all, and memory has 8 MiB available",
			swapState{WantMiB: 8192, Conf: conf8, AvailKiB: 8192,
				Areas: []area{{"/swap.img", true, 3072}, {"/dev/sdb2", false, 3072}, {"/dev/sdc2", false, 1}}}},
		{"another zram device stays", "", swapState{WantMiB: 8192, Areas: []area{{"/dev/zram1", false, 1 << 30}}, AvailKiB: 1}},
	} {
		err := tt.s.guard()
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%s: guard = %v, want %q", tt.name, err, tt.want)
		}
	}
}

func TestStale(t *testing.T) {
	on := []area{{zramDev, false, 0}}
	for _, tt := range []struct {
		name string
		s    swapState
		want bool
	}{
		{"no device", swapState{WantMiB: 64}, false},
		{"the wanted size, swapped to", swapState{WantMiB: 64, DiskBytes: 64 << 20, Areas: on}, false},
		{"another size", swapState{WantMiB: 64, DiskBytes: 4096 << 20, Areas: on}, true},
		{"a size and no swap, as a failed restart leaves it", swapState{WantMiB: 64, DiskBytes: 64 << 20}, true},
		{"another device's swap alone", swapState{WantMiB: 64, DiskBytes: 64 << 20, Areas: []area{{"/dev/zram1", false, 0}}}, true},
	} {
		if got := tt.s.stale(); got != tt.want {
			t.Errorf("%s: stale = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestFilesThatGo(t *testing.T) {
	s := swapState{Areas: []area{{"/mnt/swapfile", true, 0}, {"/dev/sda2", false, 0}, {zramDev, false, 0}, {"/swap.img", true, 0}}}
	if got, want := s.files(), []string{"/swap.img", "/mnt/swapfile"}; !slices.Equal(got, want) {
		t.Errorf("files = %q, want %q: the installer's and each other area's file, never a device", got, want)
	}
}

func TestConfText(t *testing.T) {
	if got := string(confText(64)); !strings.HasPrefix(got, "# Written by github.com/zadykian/ws") || !strings.HasSuffix(got, "\n[zram0]\nzram-size = 64\n") {
		t.Errorf("config of 64 MiB:\n%s", got)
	}
	if got := string(confText(0)); strings.Contains(got, "[zram") {
		t.Errorf("config of none:\n%s\nwant no device's section", got)
	}
}
