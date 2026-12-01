package values

import "fmt"

// check refuses a cap that would bound the telemetry at nothing or at more than the disk.
func (s Signoz) check() error {
	if s.StorageCapGiB < 1 {
		return fmt.Errorf("WS_SIGNOZ_STORAGE_CAP_GIB %d is under 1", s.StorageCapGiB)
	}
	if s.StorageCapDiskPercent < 1 || s.StorageCapDiskPercent > 100 {
		return fmt.Errorf("WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT %d is not from 1 to 100", s.StorageCapDiskPercent)
	}
	return nil
}
