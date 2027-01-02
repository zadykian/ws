package cli

import (
	"reflect"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// A host's ufw lets Docker's networks reach the collector's socket on the bridge address, and a
// guest, which holds no filter, has no such rule.
func TestHostLetsDockersContainersSendToTheCollector(t *testing.T) {
	t.Parallel()
	got, err := planned(t, loadHost(t, kind.Env{M: effecttest.NewMachine()}, values.DefaultHost()), "state/otelcol-docker-ufw")
	want := []string{
		"ufw allow in on docker0 from any to 172.17.0.1 port 4317 proto tcp",
		"ufw allow in on br-+ from any to 172.17.0.1 port 4317 proto tcp",
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %q, %v, want %q", got, err, want)
	}
	if slices.Contains(specLines(t, "guest", values.Default()), "state/otelcol-docker-ufw") {
		t.Error("the guest holds the ufw rule")
	}
}
