package wire

import "testing"

func TestSizeRoundTrip(t *testing.T) {
	t.Parallel()
	rows, cols, err := ParseSize(SizePayload(50, 65535))
	if err != nil || rows != 50 || cols != 65535 {
		t.Errorf("size %d %d, %v", rows, cols, err)
	}
	if _, _, err := ParseSize([]byte{0, 1, 2}); err == nil {
		t.Error("a size of three bytes read")
	}
}
