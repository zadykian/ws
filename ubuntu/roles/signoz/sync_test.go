package signoz

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/signoz/internal/api"
)

func TestSyncRunsReadyFirst(t *testing.T) {
	t.Parallel()
	var names, waits []string
	for _, s := range Sync(effecttest.NewMachine(), &effecttest.Out{}) {
		names, waits = append(names, s.Name()), append(waits, s.WaitsOn())
	}
	if want := []string{"signoz ready", "signoz retention", "signoz dashboards"}; !slices.Equal(names, want) {
		t.Errorf("steps = %q, want %q", names, want)
	}
	// The retention is no precondition of the dashboards: both wait on the API alone.
	if want := []string{"", "signoz ready", "signoz ready"}; !slices.Equal(waits, want) {
		t.Errorf("waits = %q, want %q", waits, want)
	}
}

// The sync asks SigNoz's API on the port that the forged compose file publishes, on loopback.
func TestSyncAsksThePublishedPort(t *testing.T) {
	t.Parallel()
	compose, err := os.ReadFile("deployment/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if port := strings.TrimPrefix(apiURL, "http://"); !strings.Contains(string(compose), "\n    - "+port+":8080\n") {
		t.Errorf("%s is no port that compose.yaml publishes SigNoz on", apiURL)
	}
}

// signozHolding returns the client of a fake SigNoz, and a machine whose migrator is done. SigNoz
// keeps logs for logsDays, traces and metrics for 90 days, and holds the dashboards that the files of
// names give.
func signozHolding(t *testing.T, logsDays int, names ...string) (api.Client, *effecttest.Machine) {
	t.Helper()
	mux := http.NewServeMux()
	answer := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, body) })
	}
	answer("/api/v2/readyz", `{"status": "success", "data": {"healthy": true, "services": {}}}`)
	answer("/api/v1/settings/ttl", `{"traces_ttl_duration_hrs": 2160, "metrics_ttl_duration_hrs": 2160, "status": "success"}`)
	answer("/api/v2/settings/ttl", fmt.Sprintf(`{"default_ttl_days": %d, "status": "success", "ttl_conditions": []}`, logsDays))
	list := []map[string]string{}
	for _, name := range names {
		file, err := os.ReadFile("internal/dashboards/dashboards/" + name + ".json") //nolint:gosec // a dashboard of the tree, named by the test
		if err != nil {
			t.Fatal(err)
		}
		answer("/api/v2/dashboards/"+name, `{"data": `+string(file)+`}`)
		list = append(list, map[string]string{"id": name, "name": name})
	}
	held, err := json.Marshal(map[string]any{"data": map[string]any{"dashboards": list, "total": len(list)}})
	if err != nil {
		t.Fatal(err)
	}
	answer("/api/v2/dashboards", string(held))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	m := effecttest.NewMachine()
	m.Results["docker container ls --all --filter name=^signoz-telemetrystore-migrator$ --format {{.Status}}"] =
		effecttest.Result{Out: []byte("Exited (0) 1 hour ago\n")}
	return api.Client{URL: srv.URL, HTTP: srv.Client()}, m
}

func TestSyncPlansWhatSigNozLacks(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		logsDays int
		held     []string
		want     []string
	}{
		"in sync": {90, []string{"host", "claude"}, nil},
		"another retention": {15, []string{"host", "claude"},
			[]string{"say: signoz retention: set the retention of logs to 90 days (now logs: 15 days, success)"}},
		"no dashboard": {90, nil,
			[]string{"say: signoz dashboards: create the dashboard host", "say: signoz dashboards: create the dashboard claude"}},
	} {
		client, m := signozHolding(t, tc.logsDays, tc.held...)
		out := &effecttest.Out{}
		changed, err := step.Run(t.Context(), syncBy(client, m, out), out, true)
		if err != nil || changed != (tc.want != nil) || !slices.Equal(out.Lines, tc.want) {
			t.Errorf("%s: changed = %t, %v, said %q; want %q", name, changed, err, out.Lines, tc.want)
		}
	}
}
