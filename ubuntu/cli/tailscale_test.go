package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/ubuntu/roles/tailscale"
)

const (
	tailscaleBin = "/usr/bin/tailscale"
	// tailscaleKey is a secret of the form, plainly made up.
	tailscaleKey = "tskey-client-notARealIdXX-notARealSecretXXXXXXXXXXXXXXXXXXXXXX"
)

// tailscaleTask is the env of the secrets task's run, as fnox sets the input.
func tailscaleTask(key string) map[string]string {
	return map[string]string{"MISE_TASK_NAME": secretsTask, tailnet.AuthKeyVar: key}
}

// loggedOutHost is a host whose client reports a node that needs a login.
func loggedOutHost() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files[tailscaleBin] = []byte("tailscale")
	m.Files[tailscale.Mark] = []byte("a run of ws ubuntu host tailscale up held an auth key\n")
	m.Results[tailscaleBin+" status --json"] = effecttest.Result{Out: []byte(`{"BackendState": "NeedsLogin"}`)}
	m.Results[tailscaleBin+" debug prefs"] = effecttest.Result{Out: []byte(
		`{"RouteAll": false, "CorpDNS": true, "NetfilterMode": 2, "AdvertiseTags": null, "AutoUpdate": {"Apply": "unset"}}`)}
	return m
}

// runTailscale runs ws ubuntu host tailscale with args on m, in a run whose env is env.
func runTailscale(m *effecttest.Machine, env map[string]string, args ...string) (int, string, string) {
	p := clitest.WithEnv(fakeProcess(), env)
	p.Machine, p.Euid = m, 0
	return runWs(p, "", append([]string{"ubuntu", "host", "tailscale"}, args...)...)
}

// The input is the secrets task's alone: a shell that holds a stale key, or a run of no task, joins
// no node.
func TestTailscaleUpPlansOnlyUnderTheTask(t *testing.T) {
	t.Parallel()
	stale := map[string]string{tailnet.AuthKeyVar: tailscaleKey}
	for name, env := range map[string]map[string]string{"stale shell": stale, "other task": {"MISE_TASK_NAME": "build", tailnet.AuthKeyVar: tailscaleKey},
		"empty key": tailscaleTask("")} {
		m := loggedOutHost()
		status, _, stderr := runTailscale(m, env, "up", "--check")
		if status != 0 || !strings.Contains(stderr, "the run holds no auth key") {
			t.Errorf("%s: status = %d, stderr %q; want a pass that says no key", name, status, stderr)
		}
		if slices.ContainsFunc(m.Calls, func(c string) bool { return !strings.HasPrefix(c, "read ") }) {
			t.Errorf("%s: calls %q, want reads alone", name, m.Calls)
		}
	}
}

func TestTailscaleUpCheckFindsALoggedOutNodeDue(t *testing.T) {
	t.Parallel()
	m := loggedOutHost()
	status, _, stderr := runTailscale(m, tailscaleTask(tailscaleKey), "up", "--check")
	if status != 1 || !strings.Contains(stderr, "to do: run tailscale up, as the node is NeedsLogin") {
		t.Errorf("status = %d, stderr %q; want up due", status, stderr)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, " up ") || strings.HasPrefix(c, "write") }) {
		t.Errorf("calls %q; --check changed something", m.Calls)
	}
	if strings.Contains(stderr, tailscaleKey) {
		t.Error("the output holds the key")
	}
}

func TestTailscaleUpRunsTheClient(t *testing.T) {
	t.Parallel()
	m := loggedOutHost()
	m.Results[tailscaleBin+" up --auth-key=file:/run/ws-tailscale/authkey --advertise-tags="+tailnet.HostTag+" --reset --timeout=5m "+
		"--netfilter-mode=off --accept-dns=false --accept-routes=false --snat-subnet-routes=true --advertise-exit-node --advertise-routes=10.99.0.0/21"] = effecttest.Result{}
	m.Results[tailscaleBin+" set --auto-update=false"] = effecttest.Result{}
	status, stdout, stderr := runTailscale(m, tailscaleTask(tailscaleKey), "up")
	if status != 0 {
		t.Fatalf("status = %d, stderr %q", status, stderr)
	}
	if strings.Contains(strings.Join(m.Calls, "\n")+stdout+stderr, "tskey-client-") {
		t.Error("a call or the output holds the key")
	}
	if !slices.Contains(m.Calls, "root rm -rf -- /run/ws-tailscale") {
		t.Errorf("calls %q, want the key's directory removed", m.Calls)
	}
}

// The OAuth client's secret is the host's input, which tailscale's file declares.
func TestTailscalesInputIsTheSecretsKeys(t *testing.T) {
	t.Parallel()
	if in, has := secretsKeyFiles(t)["tailscale"].Bootstrap.Secrets[tailnet.AuthKeyVar]; !has || !in.AllowEmpty {
		t.Errorf("tailscale's mise.secrets.toml declares no %s that allows empty", tailnet.AuthKeyVar)
	}
}

// A host's slot is the route that the node advertises: the host's file gives it to the command.
func TestTailscaleUpAdvertisesTheHostsSlot(t *testing.T) {
	t.Parallel()
	m := loggedOutHost()
	m.Files[hostVars] = []byte("WS_SLOT: 2\n")
	m.Results[tailscaleBin+" up --auth-key=file:/run/ws-tailscale/authkey --advertise-tags="+tailnet.HostTag+" --reset --timeout=5m "+
		"--netfilter-mode=off --accept-dns=false --accept-routes=false --snat-subnet-routes=true "+
		"--advertise-exit-node --advertise-routes=10.99.16.0/21"] = effecttest.Result{}
	m.Results[tailscaleBin+" set --auto-update=false"] = effecttest.Result{}
	if status, _, stderr := runTailscale(m, tailscaleTask(tailscaleKey), "up"); status != 0 {
		t.Fatalf("status = %d, stderr %q", status, stderr)
	}
}

// A host with a VPN advertises its floors after its slot, each once, and one whose VPN is off its
// slot alone. The check names a floor that the console has not approved.
func TestTailscaleAdvertisesTheVPNsFloors(t *testing.T) {
	t.Parallel()
	const floors = "WS_SLOT: 2\nWS_VPN_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n"
	const twice = "WS_SLOT: 2\nWS_VPN_FLOORS: [10.20.0.0/16, 10.20.9.0/16]\n"
	for yml, routes := range map[string]string{
		vpnOn + floors + vpnResolver: "10.99.16.0/21,10.20.0.0/16,198.51.100.0/24", floors + vpnResolver: "10.99.16.0/21",
		vpnOn + twice + vpnResolver: "10.99.16.0/21,10.20.0.0/16",
	} {
		m := loggedOutHost()
		vpnHostFiles(m, yml)
		m.Results[tailscaleBin+" up --auth-key=file:/run/ws-tailscale/authkey --advertise-tags="+tailnet.HostTag+" --reset --timeout=5m "+
			"--netfilter-mode=off --accept-dns=false --accept-routes=false --snat-subnet-routes=true "+
			"--advertise-exit-node --advertise-routes="+routes] = effecttest.Result{}
		m.Results[tailscaleBin+" set --auto-update=false"] = effecttest.Result{}
		if status, _, stderr := runTailscale(m, tailscaleTask(tailscaleKey), "up"); status != 0 {
			t.Errorf("routes %s: status = %d, stderr %q", routes, status, stderr)
		}
	}
	m := loggedOutHost()
	vpnHostFiles(m, vpnOn+floors+vpnResolver)
	m.Results[tailscaleBin+" status --json"] = effecttest.Result{Out: []byte(
		`{"BackendState": "Running", "Self": {"PrimaryRoutes": ["10.99.16.0/21", "10.20.0.0/16"], "ExitNodeOption": true}}`)}
	status, stdout, _ := runTailscale(m, nil, "check")
	if status != 1 || stdout != "the tailnet serves no route 198.51.100.0/24: approve it in the admin console\n" {
		t.Errorf("status = %d, stdout %q; want the floor named alone", status, stdout)
	}
}

// The check prints a line for each problem and exits 1, and a host with no mark passes with a note.
func TestTailscaleCheckSaysWhatFails(t *testing.T) {
	t.Parallel()
	m := loggedOutHost()
	status, stdout, _ := runTailscale(m, nil, "check")
	if status != 1 || !strings.Contains(stdout, "the node is NeedsLogin, not Running\n") ||
		!strings.Contains(stdout, "the tailnet serves no route 10.99.0.0/21") {
		t.Errorf("status = %d, stdout %q; want the two problems", status, stdout)
	}
	m.Results[tailscaleBin+" status --json"] = effecttest.Result{Out: []byte(`{"BackendState": "Running", "Self": {"PrimaryRoutes": ["10.99.0.0/21"], "ExitNodeOption": true}}`)}
	if status, stdout, _ := runTailscale(m, nil, "check"); status != 0 || stdout != "tailscale: the node is Running, and the tailnet serves 10.99.0.0/21 and the exit node\n" {
		t.Errorf("status = %d, stdout %q; want a pass", status, stdout)
	}
	delete(m.Files, tailscale.Mark)
	if status, stdout, _ := runTailscale(m, nil, "check"); status != 0 || !strings.Contains(stdout, "goes unchecked") {
		t.Errorf("status = %d, stdout %q; want a note", status, stdout)
	}
}
