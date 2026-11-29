package otelcol_test

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/ubuntu/values"
)

// pipelines returns the config's pipelines by name.
func pipelines(parsed map[string]any) map[string]map[string]any {
	all, _ := parsed["service"].(map[string]any)["pipelines"].(map[string]any)
	got := map[string]map[string]any{}
	for name, p := range all {
		got[name], _ = p.(map[string]any)
	}
	return got
}

// The host's collector takes the guests' data by gRPC alone, on the port that their devices connect
// to (TestADeviceToSigNozsIntakeIsEditedToTheCollector). A guest's takes none.
func TestTheHostReceivesTheGuestsOnTheirDevicesPort(t *testing.T) {
	guest, _ := values.Parse(nil)
	host, _ := values.ParseHost(nil)
	for name, c := range map[string]struct {
		data any
		want bool
	}{"a guest": {guest, false}, "the host": {host, true}} {
		receivers, _ := rendered(t, c.data, "")["receivers"].(map[string]any)
		guests, has := receivers["otlp/guests"].(map[string]any)
		if has != c.want {
			t.Fatalf("%s: the receiver otlp/guests is there %v, want %v", name, has, c.want)
		}
		if !has {
			continue
		}
		protocols, _ := guests["protocols"].(map[string]any)
		grpc, _ := protocols["grpc"].(map[string]any)
		if _, http := protocols["http"]; http || grpc["endpoint"] != values.GuestsIntake {
			t.Errorf("%s: otlp/guests takes %v, want gRPC alone on %s", name, protocols, values.GuestsIntake)
		}
	}
}

// Each signal of the guests goes to SigNoz with the name that the guest gave it. So its pipeline
// runs no resource_detection, which would put the host's in its place.
func TestTheGuestsDataKeepsItsName(t *testing.T) {
	host, _ := values.ParseHost(nil)
	all := pipelines(rendered(t, host, ""))
	for _, signal := range []string{"traces", "metrics", "logs"} {
		p := all[signal+"/guests"]
		processors, _ := p["processors"].([]any)
		receivers, _ := p["receivers"].([]any)
		exporters, _ := p["exporters"].([]any)
		if !slices.Equal(receivers, []any{"otlp/guests"}) || !slices.Equal(exporters, []any{"otlp_grpc/signoz"}) ||
			len(processors) == 0 || processors[0] != "memory_limiter" || processors[len(processors)-1] != "batch" ||
			slices.Contains(processors, any("resource_detection")) {
			t.Errorf("pipeline %s/guests = %v, want otlp/guests to SigNoz, from memory_limiter to batch, with no resource_detection", signal, p)
		}
	}
	for name, p := range all {
		receivers, _ := p["receivers"].([]any)
		processors, _ := p["processors"].([]any)
		if slices.Contains(receivers, any("otlp/guests")) && slices.Contains(processors, any("resource_detection")) {
			t.Errorf("pipeline %s takes the guests' data and runs resource_detection", name)
		}
	}
}
