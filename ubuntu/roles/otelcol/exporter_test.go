package otelcol_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

func exporter(config map[string]any, name string) map[string]any {
	all, _ := config["exporters"].(map[string]any)
	got, _ := all[name].(map[string]any)
	return got
}

// rendered runs the collector's service on a host whose claude.env holds env, and returns the config
// that it writes.
func rendered(t *testing.T, env string) map[string]any {
	m, e := hostMachine(t, env)
	if _, err := step.Run(t.Context(), kind.Steps(collector(t, e)), e.Out, false); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(m.Files[config], &parsed); err != nil {
		t.Fatalf("the config is no YAML: %v", err)
	}
	return parsed
}

// SigNoz takes the collector's data by gRPC with no TLS, at its intake on the host's loopback.
func TestCollectorSendsToSigNozsIntake(t *testing.T) {
	t.Parallel()
	signoz := exporter(rendered(t, ""), "otlp_grpc/signoz")
	tls, _ := signoz["tls"].(map[string]any)
	const intake = "127.0.0.1:14317"
	if signoz["endpoint"] != intake || tls["insecure"] != true {
		t.Errorf("exporter otlp_grpc/signoz = %v, want %s with no TLS", signoz, intake)
	}
}

// The Host dashboard's temperatures and fans come from node_exporter, which the pipeline of the
// host's metrics scrapes.
func TestTheHostsMetricsTakeNodeExporter(t *testing.T) {
	t.Parallel()
	parsed := rendered(t, "")
	all, _ := parsed["receivers"].(map[string]any)
	_, has := all["prometheus"]
	if taken, _ := pipelines(parsed)["metrics"]["receivers"].([]any); !has || !slices.Contains(taken, any("prometheus")) {
		t.Errorf("the prometheus receiver is defined %v, in the pipeline %v; want it in both", has, taken)
	}
}

// SigNoz takes the host collector's data from every pipeline but the one that sends claude's
// metrics on. Those are the host's and its guests', without a machine's name.
func TestCollectorSendsEachPipelineToSigNozButClaudes(t *testing.T) {
	t.Parallel()
	m, e := hostMachine(t, variable+"=https://c.example:4317\n")
	if _, err := step.Run(t.Context(), kind.Steps(collector(t, e)), e.Out, false); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(m.Files[config], &parsed); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(m.Files[config]), "otlp_http") {
		t.Error("the config still sends by OTLP/HTTP")
	}
	all := pipelines(parsed)
	for name, p := range all {
		want := []any{"otlp_grpc/signoz"}
		if name == "metrics/claude" {
			want = []any{"otlp_grpc/claude"}
		}
		if got, _ := p["exporters"].([]any); !slices.Equal(got, want) {
			t.Errorf("pipeline %s exports to %v, want %v", name, got, want)
		}
	}
	claude := all["metrics/claude"]
	if got, _ := claude["receivers"].([]any); !slices.Equal(got, []any{"otlp", "otlp/guests"}) {
		t.Errorf("metrics/claude takes %v, want the host's otlp and its guests'", got)
	}
	processors, _ := claude["processors"].([]any)
	filter, drop := slices.Index(processors, any("filter/claude")), slices.Index(processors, any("resource/claude"))
	if filter < 0 || drop < filter || slices.Contains(processors, any("resource_detection")) {
		t.Errorf("metrics/claude runs %v, want resource/claude after filter/claude and no resource_detection", processors)
	}
	defined, _ := parsed["processors"].(map[string]any)
	vcs := map[string]any{"pattern": `^vcs\.`, "action": "delete"}
	resource, _ := defined["resource/claude"].(map[string]any)
	if want := []any{map[string]any{"key": "host.name", "action": "delete"}, map[string]any{"key": "host.id", "action": "delete"}, vcs}; !reflect.DeepEqual(resource["attributes"], want) {
		t.Errorf("resource/claude = %v, want the deletes of host.name, of host.id and of vcs.* alone", resource)
	}
	points, _ := defined["attributes/claude"].(map[string]any)
	if at := slices.Index(processors, any("attributes/claude")); at < drop || !reflect.DeepEqual(points["actions"], []any{vcs}) {
		t.Errorf("metrics/claude runs %v with attributes/claude = %v, want the delete of vcs.* after resource/claude", processors, points)
	}
}
