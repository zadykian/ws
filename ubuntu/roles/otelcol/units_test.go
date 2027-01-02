package otelcol_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

const (
	envFile  = "/etc/otelcol-contrib/claude.env"
	config   = "/etc/otelcol-contrib/config.yaml"
	variable = "OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT"
	dropIns  = "/etc/systemd/system/otelcol-contrib.service.d/"
)

func specText(t *testing.T, name string) []byte {
	text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named by the test
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// endpointCheck returns the check of claude.env's part in units.toml.tmpl: the command that refuses a
// bad endpoint, {} standing for the file.
func endpointCheck(t *testing.T) []string { return checkOf(t, envFile) }

func checkOf(t *testing.T, path string) []string {
	var spec struct {
		Service map[string]struct {
			File []struct {
				Path  string   `toml:"path"`
				Check []string `toml:"check"`
			} `toml:"file"`
		} `toml:"service"`
	}
	if err := toml.Unmarshal(renderedSpec(t), &spec); err != nil {
		t.Fatal(err)
	}
	for _, f := range spec.Service["otelcol"].File {
		if f.Path == path {
			return f.Check
		}
	}
	t.Fatalf("units.toml.tmpl has no part for %s", path)
	return nil
}

func TestEndpointCheck(t *testing.T) {
	t.Parallel()
	check := endpointCheck(t)
	dir := t.TempDir()
	for _, c := range []struct {
		url string
		ok  bool
	}{
		{"http://collector.example:4317", true},
		{"https://10.0.0.5:4318", true},
		{"https://[fd00::1]:4317", true},
		{"http://host_name:4317", true},
		{"collector:4317", false},
		{"http://collector", false},
		{"http://collector:0", false},
		{"http://collector:65535", true},
		{"http://collector:65536", false},
		{"http://collector:99999", false},
		{"http://collector:100000", false},
		{"http://collector:4317/path", false},
		{"HTTP://collector:4317", false},
		{"http://127.0.0.1:4317", false},
		{"http://127.0.0.1:4318", true},
		{"http://0.0.0.0:4317", false},
		{"http://[::]:4317", false},
		{"http://[::1]:4317", false},
		{"http://[0:0:0:0:0:0:0:1]:4317", false},
		{"http://[fd00::1]:4319", true},
		{"http://[0:0::0]:4317", false},
		{"http://[::ffff:127.0.0.1]:4317", false},
		{"http://[::ffff:7f00:1]:4317", false},
		{"http://[::ffff:7F00:0001]:4319", false},
		{"http://[0:0:0:0:0:ffff:7f00:1]:4319", false},
		{"http://[::ffff:0:0]:4319", false},
		{"http://[::ffff:7f00:2]:4319", true},
		{"http://localhost:4317", false},
		{"https://LocalHost.:4317", false},
		{"http://a.localhost:4317", false},
		{"http://notlocalhost:4317", true},
		{"http://172.17.0.1:4317", false},
		{"https://172.17.0.1:4317", false},
		{"http://172.17.0.1:4318", true},
		{"http://172x17y0z1:4317", true},
		{"http://127.0.0.1:4319", false},
		{"http://localhost:4319", false},
		{"http://[::1]:4319", false},
		{"http://[::]:4319", false},
		{"http://0.0.0.0:4319", false},
		{"https://collector.example:4319", true},
	} {
		path := filepath.Join(dir, "claude.env")
		if err := os.WriteFile(path, []byte("# header\n"+variable+"="+c.url+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		args := slices.Clone(check[1:])
		args[len(args)-1] = path
		cmd := exec.Command(check[0], args...) //nolint:gosec // the role's own check, run on a file of the test
		if err := cmd.Run(); (err == nil) != c.ok {
			t.Errorf("check of %q = %v, want ok %v", c.url, err, c.ok)
		}
	}
}

// checkLine is the command line of a part's check, as the machine sees it: {} is the staged file.
func checkLine(t *testing.T, path string) string {
	check := slices.Clone(checkOf(t, path))
	for i, a := range check {
		check[i] = strings.ReplaceAll(a, "{}", path+".ws-check")
	}
	return strings.Join(check, " ")
}

// collector loads otelcol's units and returns the collector's service unit.
func collector(t *testing.T, m *effecttest.Machine, e kind.Env) []kind.Unit {
	return only(loaded(t, m, e), "service/otelcol")
}

func only(all []kind.Unit, names ...string) []kind.Unit {
	return slices.DeleteFunc(all, func(u kind.Unit) bool { return !slices.Contains(names, u.Name) })
}

// loaded loads every one of otelcol's units by e on m, with a stand-in for signoz's sync, which the
// .deb waits on.
func loaded(t *testing.T, m *effecttest.Machine, e kind.Env) []kind.Unit {
	fsys := rolestest.Specs(t, "otelcol/units.toml.tmpl", "otelcol/files/journal.conf", "otelcol/files/claude.conf",
		"otelcol/files/tokens.conf", "otelcol/files/oom.conf", "otelcol/files/claude.env.tmpl", "otelcol/files/config.yaml.tmpl",
		"otelcol/files/otelcol-docker.service", "otelcol/files/otelcol-docker.socket.tmpl")
	// The .deb's install is apt's, which the test leaves out: the service waits on nothing here.
	spec := fsys["otelcol/units.toml.tmpl"]
	spec.Data = bytes.Replace(spec.Data, []byte("after = \"deb/otelcol\"\n"), nil, 1)
	fsys["signoz/units.toml.tmpl"] = &fstest.MapFile{
		Data: []byte("[state.signoz-sync.run]\nuser = \"root\"\ncommand = [\"true\"]\ncreates = [\"/etc\"]\n")}
	return rolestest.UnitsOn(t, m, e, fsys)
}

func TestCollectorFilesFollowTheEndpoint(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		env, endpoint   string
		remote, tlsFree bool
	}{
		{"", "", false, false},
		{"OTHER=1\n", "", false, false},
		{variable + "=https://c.example:4317\n", "https://c.example:4317", true, false},
		{"export " + variable + "='http://c.example:4317'\n", "http://c.example:4317", true, true},
	} {
		m, e := hostMachine(t, c.env)
		units := collector(t, m, e)
		if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
			t.Fatalf("env %q: %v", c.env, err)
		}
		config := m.Files[config]
		var parsed map[string]any
		if err := yaml.Unmarshal(config, &parsed); err != nil {
			t.Fatalf("env %q: the config is no YAML: %v", c.env, err)
		}
		if got := strings.Contains(string(config), "metrics/claude:"); got != c.remote {
			t.Errorf("env %q: claude's pipeline = %v, want %v", c.env, got, c.remote)
		}
		claude := exporter(parsed, "otlp_grpc/claude")
		if got := claude["tls"] != nil; got != c.tlsFree {
			t.Errorf("env %q: claude's exporter has tls %v, want %v", c.env, claude["tls"], c.tlsFree)
		}
		if c.endpoint != "" && strings.Contains(string(config), c.endpoint) {
			t.Errorf("env %q: the config holds the endpoint", c.env)
		}
		got, ok := m.Files[envFile]
		if want := c.endpoint != ""; ok != want {
			t.Fatalf("env %q: claude.env present = %v, want %v", c.env, ok, want)
		}
		if ok && (!strings.Contains(string(got), "\n"+variable+"="+c.endpoint+"\n") || m.Modes[envFile] != 0o600) {
			t.Errorf("env %q: claude.env = %q, mode %o; want the line, 0600", c.env, got, m.Modes[envFile])
		}
		for _, name := range []string{"journal.conf", "claude.conf", "tokens.conf", "oom.conf"} {
			if len(m.Files[dropIns+name]) == 0 {
				t.Errorf("env %q: %s is not written", c.env, name)
			}
		}
	}
}

func TestEndpointGoneRemovesClaudeEnv(t *testing.T) {
	t.Parallel()
	m, e := hostMachine(t, variable+"=https://c.example:4317\n")
	if _, err := step.Run(t.Context(), kind.Steps(collector(t, m, e)), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	units := collector(t, m, secretsRun(e, ""))
	if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files[envFile]; ok {
		t.Error("claude.env stayed where no endpoint is set")
	}
	if strings.Contains(string(m.Files[config]), "metrics/claude:") {
		t.Error("the config keeps claude's pipeline")
	}
}
