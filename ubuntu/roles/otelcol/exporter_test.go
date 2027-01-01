package otelcol_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

func exporter(config map[string]any, name string) map[string]any {
	all, _ := config["exporters"].(map[string]any)
	got, _ := all[name].(map[string]any)
	return got
}

// rendered runs the collector's service over the side's values and returns the config it writes.
func rendered(t *testing.T, data any, env string) map[string]any {
	m, e := machineOf(t, env, data)
	if _, err := step.Run(t.Context(), kind.Steps(collector(t, e)), e.Out, false); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(m.Files[config], &parsed); err != nil {
		t.Fatalf("the config is no YAML: %v", err)
	}
	return parsed
}

// SigNoz takes the collector's data by gRPC with no TLS, at the one endpoint that each side's values
// give. That is the loopback intake on the host, and the socket in a guest.
func TestCollectorSendsToSigNozAtItsSidesEndpoint(t *testing.T) {
	t.Parallel()
	guest, err := values.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	host, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		data any
		want string
	}{
		"a guest":  {guest, "unix:///var/lib/ws/handles/otlp.sock"},
		"the host": {host, "127.0.0.1:14317"},
	} {
		signoz := exporter(rendered(t, c.data, ""), "otlp_grpc/signoz")
		tls, _ := signoz["tls"].(map[string]any)
		if signoz["endpoint"] != c.want || tls["insecure"] != true {
			t.Errorf("%s: exporter otlp_grpc/signoz = %v, want %s with no TLS", name, signoz, c.want)
		}
	}
}

// Temperatures and fans are the host's: a guest's sysfs shows the host's hwmon, so a guest would send
// them under its own name.
func TestOnlyTheHostScrapesNodeExporter(t *testing.T) {
	t.Parallel()
	guest, _ := values.Parse(nil)
	host, _ := values.ParseHost(nil)
	for name, c := range map[string]struct {
		data any
		want bool
	}{"a guest": {guest, false}, "the host": {host, true}} {
		parsed := rendered(t, c.data, "")
		receivers, _ := parsed["receivers"].(map[string]any)
		_, has := receivers["prometheus"]
		metrics := parsed["service"].(map[string]any)["pipelines"].(map[string]any)["metrics"].(map[string]any)["receivers"].([]any)
		if has != c.want || slices.Contains(metrics, any("prometheus")) != c.want {
			t.Errorf("%s: the prometheus receiver is defined %v, in the pipeline %v; want %v", name, has, metrics, c.want)
		}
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

// A guest's collector has no exporter of claude's, an endpoint given or not: its host sends them on.
func TestAGuestSendsNoClaudesMetricsOn(t *testing.T) {
	t.Parallel()
	guest, _ := values.Parse(nil)
	parsed := rendered(t, guest, variable+"=https://c.example:4317\n")
	processors, _ := parsed["processors"].(map[string]any)
	if _, has := processors["filter/claude"]; has || len(exporter(parsed, "otlp_grpc/claude")) != 0 {
		t.Errorf("a guest's config has filter/claude %v, otlp_grpc/claude %v", has, exporter(parsed, "otlp_grpc/claude"))
	}
	if _, has := pipelines(parsed)["metrics/claude"]; has {
		t.Error("a guest's config has metrics/claude")
	}
}
