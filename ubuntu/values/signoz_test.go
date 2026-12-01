package values

import (
	"strings"
	"testing"
)

func TestSignozKeepsNinetyDaysUnderTheSmallerOfTwoCaps(t *testing.T) {
	s := DefaultHost().Signoz
	if s.RetentionDays != 90 || s.StorageCapGiB != 256 || s.StorageCapDiskPercent != 25 {
		t.Errorf("defaults = %d days, %d GiB, %d%%, want 90, 256, 25", s.RetentionDays, s.StorageCapGiB, s.StorageCapDiskPercent)
	}
}

func TestParseHostRefusesACapOutOfRange(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"WS_SIGNOZ_STORAGE_CAP_GIB: 0", "WS_SIGNOZ_STORAGE_CAP_GIB 0 is under 1"},
		{"WS_SIGNOZ_STORAGE_CAP_GIB: -5", "WS_SIGNOZ_STORAGE_CAP_GIB -5 is under 1"},
		{"WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT: 0", "WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT 0 is not from 1 to 100"},
		{"WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT: 101", "WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT 101 is not from 1 to 100"},
	} {
		if _, err := ParseHost([]byte(tc.line + "\n")); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: ParseHost = %v, want %q", tc.line, err, tc.want)
		}
	}
}

func TestParseHostTakesTheCapsKeys(t *testing.T) {
	h, err := ParseHost([]byte("WS_SIGNOZ_STORAGE_CAP_GIB: 100\nWS_SIGNOZ_STORAGE_CAP_DISK_PERCENT: 100\n"))
	if err != nil || h.Signoz.StorageCapGiB != 100 || h.Signoz.StorageCapDiskPercent != 100 {
		t.Errorf("ParseHost = %+v, %v, want 100 GiB and 100%%", h.Signoz, err)
	}
}
