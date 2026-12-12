package values

import "fmt"

// check refuses a cap that would bound the telemetry at nothing or at more than the disk. A percent
// of 0 is unset, and takes an eighth of the drive that holds root. With WS_INCUS_POOL_SOURCE set,
// root keeps the installer's size, and the unset percent takes a quarter of it.
func (s Signoz) check() error {
	if s.StorageCapGiB < 1 {
		return fmt.Errorf("WS_SIGNOZ_STORAGE_CAP_GIB %d is under 1", s.StorageCapGiB)
	}
	if s.StorageCapDiskPercent < 0 || s.StorageCapDiskPercent > 100 {
		return fmt.Errorf("WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT %d is not from 1 to 100: leave it unset for the default share",
			s.StorageCapDiskPercent)
	}
	return nil
}
