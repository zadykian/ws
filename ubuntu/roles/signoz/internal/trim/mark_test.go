package trim

import "testing"

// The volumes are those of disks of 100 GB, 200 GB and 4 TB, and of the host job's values.
func TestMarkTakesAFifthUpTo40GiBThen8GiBThenATenth(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		sizeGiB, wantGiB float64
	}{{2, 1.6}, {25, 20}, {40, 32}, {44, 36}, {80, 72}, {251, 225.9}} {
		got := float64(mark(int64(tc.sizeGiB*(1<<30)))) / (1 << 30)
		if got < tc.wantGiB-0.001 || got > tc.wantGiB+0.001 {
			t.Errorf("mark of %v GiB = %.3f GiB, want %v", tc.sizeGiB, got, tc.wantGiB)
		}
	}
}

func TestLowIsAHundredthOfTheVolumeUnderTheMark(t *testing.T) {
	t.Parallel()
	const size = 100 << 30
	if got, want := low(size), mark(size)-size/100; got != want || got >= mark(size) {
		t.Errorf("low = %d, want %d, under the mark", got, want)
	}
}
