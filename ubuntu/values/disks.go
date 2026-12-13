package values

import "fmt"

// Disks is the disks role's floors, the shares that the doctor's check disks-space holds free. One
// is of root's filesystem, and one of the pool's space that no volume reserves.
type Disks struct {
	RootFreePercent int `yaml:"WS_DISKS_ROOT_FREE_PERCENT"`
	PoolFreePercent int `yaml:"WS_DISKS_POOL_FREE_PERCENT"`
}

// defaultDisks keeps 15% of each free.
func defaultDisks() Disks { return Disks{RootFreePercent: 15, PoolFreePercent: 15} }

// check refuses a floor that no space could fail, or none could pass.
func (d Disks) check() error {
	for key, percent := range map[string]int{"WS_DISKS_ROOT_FREE_PERCENT": d.RootFreePercent, "WS_DISKS_POOL_FREE_PERCENT": d.PoolFreePercent} {
		if percent < 1 || percent > 99 {
			return fmt.Errorf("%s %d is not from 1 to 99", key, percent)
		}
	}
	return nil
}
