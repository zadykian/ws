package signoz

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/signoz/internal/api"
	"github.com/zadykian/ws/ubuntu/roles/signoz/internal/dashboards"
	"github.com/zadykian/ws/ubuntu/roles/signoz/internal/retention"
)

const (
	// apiURL is SigNoz's API, on the port that compose.yaml publishes.
	apiURL = "http://127.0.0.1:3301"
	// retentionDays is how long SigNoz keeps its traces, metrics and logs.
	retentionDays = 90
)

// Sync returns the steps of ws ubuntu host signoz sync, in the order they run. The wait for
// SigNoz's API comes first, as the retention and the dashboards both call it.
func Sync(m effect.Machine, out effect.Out) []step.Step {
	return syncBy(api.Client{URL: apiURL}, m, out)
}

// syncBy is Sync through client.
func syncBy(client api.Client, m effect.Machine, out effect.Out) []step.Step {
	return []step.Step{
		Ready{API: client},
		retention.Retention{M: m, API: client, Days: retentionDays},
		dashboards.Dashboards{Out: out, API: client, Names: []string{"host", "claude"}},
	}
}
