package signoz

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/signoz/internal/trim"
)

// Trim returns the step of ws ubuntu host signoz trim, which keeps the telemetry under the size of
// ClickHouse's volume, or under capBytes where that is above zero.
func Trim(m effect.Machine, capBytes int64) []step.Step {
	return []step.Step{trim.Trim{M: m, Mount: VolumeMount, CapBytes: capBytes}}
}
