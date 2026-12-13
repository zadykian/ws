package values

import "fmt"

// Disks is the disks role's floors: the share of root's filesystem that the doctor's check
// disks-space holds free.
type Disks struct {
	RootFreePercent int `yaml:"WS_DISKS_ROOT_FREE_PERCENT"`
}

// defaultDisks keeps 15% of root free.
func defaultDisks() Disks { return Disks{RootFreePercent: 15} }

// check refuses a floor that no filesystem could fail, or none could pass.
func (d Disks) check() error {
	if d.RootFreePercent < 1 || d.RootFreePercent > 99 {
		return fmt.Errorf("WS_DISKS_ROOT_FREE_PERCENT %d is not from 1 to 99", d.RootFreePercent)
	}
	return nil
}
