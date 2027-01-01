package otelcol_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/handles"
)

func pipelines(parsed map[string]any) map[string]map[string]any {
	all, _ := parsed["service"].(map[string]any)["pipelines"].(map[string]any)
	got := map[string]map[string]any{}
	for name, p := range all {
		got[name], _ = p.(map[string]any)
	}
	return got
}

// The collector takes the guests' data by gRPC alone, on the port that their devices connect to
// (TestADeviceToSigNozsIntakeIsEditedToTheCollector).
func TestTheHostReceivesTheGuestsOnTheirDevicesPort(t *testing.T) {
	t.Parallel()
	receivers, _ := rendered(t, "")["receivers"].(map[string]any)
	guests, _ := receivers["otlp/guests"].(map[string]any)
	protocols, _ := guests["protocols"].(map[string]any)
	grpc, _ := protocols["grpc"].(map[string]any)
	if _, http := protocols["http"]; http || grpc["endpoint"] != handles.GuestsIntake {
		t.Errorf("otlp/guests takes %v, want gRPC alone on %s", protocols, handles.GuestsIntake)
	}
}

// Each signal of the guests goes to SigNoz with the name that the guest gave it. So its pipeline
// runs no resource_detection, which would put the host's in its place.
func TestTheGuestsDataKeepsItsName(t *testing.T) {
	t.Parallel()
	all := pipelines(rendered(t, ""))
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

// A guest picks every name its data carries, the host's too. So the guests' pipelines alone mark
// each resource ws.source=guest over what the guest sent: one without the mark is the host's own.
func TestTheGuestsDataIsMarkedAsTheirs(t *testing.T) {
	t.Parallel()
	parsed := withRemote(t)
	all, _ := parsed["processors"].(map[string]any)
	mark, _ := all["resource/guests"].(map[string]any)
	if want := []any{map[string]any{"key": "ws.source", "value": "guest", "action": "upsert"}}; !reflect.DeepEqual(mark["attributes"], want) {
		t.Errorf("resource/guests = %v, want it to upsert ws.source=guest", mark)
	}
	for name, p := range pipelines(parsed) {
		processors, _ := p["processors"].([]any)
		at := slices.Index(processors, any("resource/guests"))
		if ours := strings.HasSuffix(name, "/guests"); ours != (at >= 0) || ours && at != len(processors)-2 {
			t.Errorf("pipeline %s runs %v, want resource/guests before batch in the guests' alone", name, processors)
		}
	}
}
