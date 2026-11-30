package signoz

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/signoz/internal/trim"
	"github.com/zadykian/ws/ubuntu/values"
)

// Trim returns the step of ws ubuntu host signoz trim, which keeps the telemetry under v's cap, or
// under capBytes where that is above zero.
func Trim(v values.Signoz, m effect.Machine, capBytes int64) []step.Step {
	return []step.Step{trim.Trim{M: m, CapGiB: v.StorageCapGiB, CapDiskPercent: v.StorageCapDiskPercent, CapBytes: capBytes}}
}
