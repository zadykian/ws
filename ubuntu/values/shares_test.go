package values

import (
	"strings"
	"testing"
)

func TestSizeTakesAShare(t *testing.T) {
	t.Parallel()
	for size, want := range map[Size]int{"25%": 25, "1%": 1, "100%": 100} {
		if n, ok := size.Share(); !ok || n != want || !size.valid() {
			t.Errorf("%q: Share = %d, %t, want %d", size, n, ok, want)
		}
	}
	for _, size := range []Size{"0%", "101%", "2.5%", "25 %", "%", "025%", "25%%"} {
		if _, ok := size.Share(); ok || size.valid() {
			t.Errorf("%q is taken as a share", size)
		}
	}
	if _, ok := Size("8GiB").Share(); ok || !Size("8GiB").valid() {
		t.Error("8GiB is no size in bytes")
	}
}

func TestAShareIsWholeMiBOfThePool(t *testing.T) {
	t.Parallel()
	pool := int64(100<<30 + 3)
	if got := Size("25%").text(pool); got != "25600MiB" {
		t.Errorf("25%% of 100 GiB and 3 bytes = %q, want 25600MiB", got)
	}
	if got := Size("3%").Bytes(1000 << 20); got != 30<<20 {
		t.Errorf("3%% of 1000 MiB = %d, want 30 MiB down to the MiB", got)
	}
	if got := Size("8GiB").text(pool); got != "8GiB" {
		t.Errorf("bytes resolve to %q, want them as written", got)
	}
}

// ZFS keeps a slop of 1/32 of the pool that no reservation takes, so the shares stop at 96%.
func TestSharesOverWhatZFSReservesAreRefused(t *testing.T) {
	t.Parallel()
	data := "WS_INCUS_GUESTS:\n  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 60%, docker: 30%}\n" +
		"WS_REGISTRY: {mirror: 1%, cache: 5%}\n"
	if _, err := ParseHost([]byte(data)); err != nil {
		t.Errorf("shares of 96%% = %v, want them taken", err)
	}
	if _, err := ParseHost([]byte(strings.Replace(data, "mirror: 1%", "mirror: 2%", 1))); err == nil ||
		!strings.Contains(err.Error(), "give 97% of the pool in shares: keep the sum to 96% or under") {
		t.Errorf("ParseHost = %v, want the sum of 97%% refused", err)
	}
	if _, err := ParseHost([]byte(strings.Replace(data, "cache: 5%", "cache: 8GiB", 1))); err != nil {
		t.Errorf("shares of 91%% beside bytes = %v, want them taken", err)
	}
}

func TestSizesThatPassThePoolAreRefused(t *testing.T) {
	t.Parallel()
	data := "WS_INCUS_GUESTS:\n  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 90GiB, docker: 25%}\n" +
		"WS_REGISTRY: {mirror: 1GiB, cache: 1GiB}\n"
	h, err := ParseHost([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Fit(100 << 30); err == nil ||
		!strings.Contains(err.Error(), "take 117.0 GiB, over the 95.9 GiB that the pool ws's 100.0 GiB can reserve") {
		t.Errorf("Fit = %v, want 90 GiB and a quarter of 100 GiB refused", err)
	}
	if err := h.Fit(200 << 30); err != nil {
		t.Errorf("Fit of 200 GiB = %v, want it taken", err)
	}
	if err := h.Fit(64 << 10); err == nil || !strings.Contains(err.Error(), "less than 1 MiB") {
		t.Errorf("Fit of 64 KiB = %v, want a share of no MiB refused", err)
	}
}

func TestSizedResolvesEachShareAndKeepsTheGuestsLoad(t *testing.T) {
	t.Parallel()
	data := "WS_INCUS_GUESTS:\n  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 25%, docker: 8GiB}\n" +
		"WS_REGISTRY: {mirror: 5%, cache: 1GiB}\n"
	h := loadedHost(t, data, nil)
	sized := h.Sized(100 << 30)
	g := sized.Incus.Guests[0]
	if g.Disk != "25600MiB" || g.Docker != "8GiB" || sized.Registry.Mirror != "5120MiB" || sized.Registry.CacheBytes() != 1<<30 {
		t.Errorf("sized: disk %q, docker %q, registry %+v", g.Disk, g.Docker, sized.Registry)
	}
	if _, err := g.Own(); err != nil {
		t.Errorf("the sized guest lost its own values: %v", err)
	}
	if h.Incus.Guests[0].Disk != "25%" {
		t.Errorf("Sized changed the host it was called on: %q", h.Incus.Guests[0].Disk)
	}
}

// Sizes in bytes that fill the pool but for its slop are refused, as the last volume's create would
// fail after the others were made.
func TestSizesInBytesOverWhatZFSReservesAreRefused(t *testing.T) {
	t.Parallel()
	h := loadedHost(t, "WS_INCUS_GUESTS:\n  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 60GiB, docker: 30GiB}\n"+
		"WS_REGISTRY: {mirror: 2GiB, cache: 1GiB}\n", nil)
	if err := h.Fit(96 << 30); err == nil || !strings.Contains(err.Error(), "take 93.0 GiB, over the 92.0 GiB") {
		t.Errorf("Fit of 96 GiB = %v, want 93 GiB refused", err)
	}
	if err := h.Fit(98 << 30); err != nil {
		t.Errorf("Fit of 98 GiB = %v, want 93 GiB taken", err)
	}
}
