package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

// listLimit bounds one read of the instances, as 256 forks may take a while to list.
const listLimit = 60 * time.Second

// Instance is what incus list prints of an instance that the service reads.
type Instance struct {
	Name     string            `json:"name"`
	Status   string            `json:"status"`
	Profiles []string          `json:"profiles"`
	Config   map[string]string `json:"config"`
}

// Instances lists every instance that Incus holds. The service is root, so it runs incus itself.
func Instances(ctx context.Context, m effect.Machine) ([]Instance, error) {
	bounded, cancel := context.WithTimeout(ctx, listLimit)
	defer cancel()
	out, err := m.Run(bounded, "incus", "list", "--format", "json")
	if err != nil {
		return nil, fmt.Errorf("incus list: %w", err)
	}
	var all []Instance
	if err := json.NewDecoder(bytes.NewReader(out)).Decode(&all); err != nil {
		return nil, fmt.Errorf("incus list: its output is no JSON array of instances: %w", err)
	}
	return all, nil
}
