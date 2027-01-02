package slot_test

import (
	"testing"

	"github.com/zadykian/ws/internal/slot"
)

func TestSlots(t *testing.T) {
	t.Parallel()
	for s, want := range map[slot.Slot]string{0: "10.99.0.0/21", 1: "10.99.8.0/21", 15: "10.99.120.0/21"} {
		if got := s.Net().String(); got != want {
			t.Errorf("slot %d = %s, want %s", s, got, want)
		}
	}
}

func TestRangeHoldsEverySlot(t *testing.T) {
	t.Parallel()
	for s := slot.Slot(0); s <= slot.Last; s++ {
		if net := s.Net(); net != net.Masked() || net.Bits() < slot.Range.Bits() || !slot.Range.Contains(net.Addr()) {
			t.Errorf("slot %d, %s, is outside %s", s, net, slot.Range)
		}
		if s > 0 && s.Net().Overlaps((s - 1).Net()) {
			t.Errorf("slot %d overlaps slot %d", s, s-1)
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

func TestOfTakesZeroToLastAlone(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]bool{-1: false, 0: true, slot.Last: true, slot.Last + 1: false, 256: false} {
		if s, ok := slot.Of(n); ok != want || ok && int(s) != n {
			t.Errorf("Of(%d) = %d, %v; want ok %v", n, s, ok, want)
		}
	}
}
