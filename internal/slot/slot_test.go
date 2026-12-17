package slot_test

import (
	"testing"

	"github.com/zadykian/ws/internal/slot"
)

func TestSlots(t *testing.T) {
	t.Parallel()
	for s, want := range map[slot.Slot]string{0: "10.99.0.0/24", 1: "10.99.1.0/24", 15: "10.99.15.0/24"} {
		if got := s.Net().String(); got != want {
			t.Errorf("slot %d = %s, want %s", s, got, want)
		}
	}
}

func TestRangeHoldsEverySlot(t *testing.T) {
	t.Parallel()
	for s := slot.Slot(0); s <= slot.Last; s++ {
		if !slot.Range.Contains(s.Net().Addr()) {
			t.Errorf("slot %d is outside %s", s, slot.Range)
		}
	}
	if slot.Range.Contains(slot.Slot(slot.Last + 1).Net().Addr()) {
		t.Errorf("slot %d is inside %s", slot.Last+1, slot.Range)
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]slot.Slot{"0": 0, "1": 1, "15": 15} {
		if got, ok := slot.Parse(text); !ok || got != want {
			t.Errorf("Parse(%q) = %d, %t", text, got, ok)
		}
	}
	for _, text := range []string{"16", "-1", "+1", "01", " 1", "1 ", "", "a", "256", "0x1"} {
		if _, ok := slot.Parse(text); ok {
			t.Errorf("Parse(%q) was taken", text)
		}
	}
}

func TestAtGivesTheAddressWithTheLastByte(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		s    slot.Slot
		last byte
		want string
	}{{0, 10, "10.99.0.10"}, {2, 10, "10.99.2.10"}, {15, 254, "10.99.15.254"}} {
		if got := c.s.At(c.last).String(); got != c.want {
			t.Errorf("slot %d At(%d) = %s, want %s", c.s, c.last, got, c.want)
		}
	}
}

func TestOfTakesZeroToLastAlone(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]bool{-1: false, 0: true, slot.Last: true, slot.Last + 1: false, 256: false} {
		if s, ok := slot.Of(n); ok != want || ok && int(s) != n {
			t.Errorf("Of(%d) = %d, %v; want ok %v", n, s, ok, want)
		}
	}
}
